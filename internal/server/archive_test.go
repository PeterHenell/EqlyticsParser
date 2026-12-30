package server

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	pq "github.com/parquet-go/parquet-go"

	"github.com/PeterHenell/EqlyticsParser/internal/source"
	parquetstore "github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// storedAmounts returns the damage amounts in the data folder, sorted.
func storedAmounts(t *testing.T, data string) []int64 {
	t.Helper()
	var out []int64
	filepath.WalkDir(filepath.Join(data, parquetstore.Events), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".parquet") {
			return nil
		}
		rows, err := pq.ReadFile[parquetstore.EventRow](p)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.Amount != nil {
				out = append(out, *r.Amount)
			}
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func wantAmounts(t *testing.T, data string, n int) {
	t.Helper()
	got := storedAmounts(t, data)
	if len(got) != n {
		t.Errorf("%d events stored, want %d", len(got), n)
	}
	for i := range got {
		if got[i] != int64(i+1) {
			t.Fatalf("event %d has amount %d, want %d (lost or doubled)", i, got[i], i+1)
		}
	}
}

// A game that never stops writing while the log is archived again and again:
// every line must end up stored exactly once. Each hit has its own amount.
func TestArchiveWhileGameWrites(t *testing.T) {
	for _, mode := range []string{"opens the log for each line", "keeps the log open"} {
		t.Run(mode, func(t *testing.T) {
			s, ts, dir := newTestServer(t)
			s.tailer.QuietWait = 0 // this game is never quiet
			go s.runArchiver(t.Context())
			logPath := filepath.Join(dir, "eqlog_Bob_xegony.txt")
			data := filepath.Join(dir, "data")
			start := time.Now().UTC().Add(-time.Hour)
			n := 0
			var mu sync.Mutex
			var held *os.File
			hit := func() {
				mu.Lock()
				defer mu.Unlock()
				f := held
				if f == nil {
					// Windows refuses this during the rename itself (see
					// MoveToArchive); this game then tries again.
					open := func() (err error) {
						f, err = os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
						return err
					}
					err := open()
					for try := 0; err != nil && runtime.GOOS == "windows" && try < 100; try++ {
						time.Sleep(time.Millisecond)
						err = open()
					}
					if err != nil {
						t.Error(err)
						return
					}
				}
				n++
				fmt.Fprintf(f, "[%s] You slash a rat for %d points of damage.\r\n", start.Format("Mon Jan 02 15:04:05 2006"), n)
				if mode == "keeps the log open" {
					held = f
				} else {
					f.Close()
				}
			}
			reopen := func() {
				mu.Lock()
				defer mu.Unlock()
				if held != nil {
					held.Close()
					held = nil
				}
			}
			defer reopen()
			hit()
			s.mu.Lock()
			s.cfg.LogPath, s.cfg.DataDir = logPath, data
			s.mu.Unlock()
			if res, m := do(t, "POST", ts.URL+"/api/tail/start", "", nil); res.StatusCode != 200 {
				t.Fatalf("start %v", m)
			}
			stop, stopped := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(stopped)
				for {
					select {
					case <-stop:
						return
					case <-time.After(time.Millisecond):
						hit()
					}
				}
			}()
			quiet := sync.OnceFunc(func() { close(stop); <-stopped })
			defer quiet() // also when skipped
			for i := 0; i < 4; i++ {
				waitFor(t, "archiving", func() bool {
					_, err := s.tailer.Archive(s.Config())
					if err != nil && err != errNotNow {
						if mode == "keeps the log open" {
							t.Skipf("an open file cannot be moved here: %v", err) // Windows
						}
						t.Fatal(err)
					}
					return err == nil
				})
				time.Sleep(50 * time.Millisecond)
				reopen()
				s.archiver.poke()
			}
			quiet()
			reopen()
			waitFor(t, "the last line", func() bool {
				return s.tailer.Aggregator().Snapshot().Lines == int64(n)
			})
			waitFor(t, "compression", func() bool {
				s.archiver.poke()
				arcs, _ := source.Archives(logPath)
				for _, a := range arcs {
					if !a.Compressed {
						return false
					}
				}
				return len(arcs) == 4
			})
			s.tailer.Stop()
			wantAmounts(t, data, n)

			// Starting again finds nothing to redo; a reparse reads all.
			for _, what := range []string{"start", "reparse"} {
				res, m := do(t, "POST", ts.URL+"/api/tail/"+what, "", map[string]string{"X-Eqlytics-Reparse": "1"})
				if res.StatusCode != 200 {
					t.Fatalf("%s %v", what, m)
				}
				waitFor(t, what, func() bool { return s.tailer.Status().CaughtUp })
				s.tailer.Stop()
				if e := s.tailer.Status().Error; e != "" {
					t.Fatal(e)
				}
				wantAmounts(t, data, n)
			}
		})
	}
}

func TestArchiveEndpointAndRestart(t *testing.T) {
	s, ts, dir := newTestServer(t)
	logPath := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	line := func(amount int) string {
		return fmt.Sprintf("[Tue Aug 15 21:00:0%d 2023] You slash a rat for %d points of damage.\n", amount, amount)
	}
	os.WriteFile(logPath, []byte(line(1)), 0o644)
	data := filepath.Join(dir, "data")
	s.mu.Lock()
	s.cfg.LogPath, s.cfg.DataDir = logPath, data
	s.mu.Unlock()
	hdr := map[string]string{"X-Eqlytics-Archive": "1"}
	if res, _ := do(t, "POST", ts.URL+"/api/archive", "", nil); res.StatusCode != 403 {
		t.Fatalf("without header: %v", res.Status)
	}
	// Archived without ever being followed: still read on the next start,
	// although the game has not made a new log yet.
	res, m := do(t, "POST", ts.URL+"/api/archive", "", hdr)
	if res.StatusCode != 200 || len(m["archives"].([]any)) != 1 || m["log_size"].(float64) != 0 {
		t.Fatalf("archive %v %v", res.Status, m)
	}
	if res, m := do(t, "POST", ts.URL+"/api/tail/start", "", nil); res.StatusCode != 200 {
		t.Fatalf("start without a log %v", m)
	}
	waitFor(t, "catching up", func() bool { return s.tailer.Status().CaughtUp })
	os.WriteFile(logPath, []byte(line(2)), 0o644)
	waitFor(t, "the new log", func() bool { return s.tailer.Aggregator().Snapshot().Lines == 2 })
	s.tailer.Stop()
	wantAmounts(t, data, 2)
	// The run began before the new log existed; a restart must know it.
	s.tailer.Start(s.Config())
	waitFor(t, "catching up", func() bool { return s.tailer.Status().CaughtUp })
	if n := s.tailer.Aggregator().Snapshot().Lines; n != 0 {
		t.Errorf("%d lines read again after a restart", n)
	}
	s.tailer.Stop()
	wantAmounts(t, data, 2)
}

func TestWaitQuiet(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log.txt")
	os.WriteFile(p, []byte("a\n"), 0o644)
	start := time.Now()
	waitQuiet(p, 10*time.Second)
	if d := time.Since(start); d < time.Second || d > 5*time.Second {
		t.Errorf("a quiet log took %s", d)
	}
}

func TestAutoArchive(t *testing.T) {
	s, _, dir := newTestServer(t)
	logPath := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	l := "[Tue Aug 15 21:00:00 2023] You say, 'hello'\n"
	os.WriteFile(logPath, []byte(strings.Repeat(l, (1<<20)/len(l)+1)), 0o644)
	s.cfg.LogPath, s.cfg.DataDir, s.cfg.ArchiveMB = logPath, filepath.Join(dir, "data"), 2
	s.tailer.Start(s.Config())
	waitFor(t, "catching up", func() bool { return s.tailer.Status().CaughtUp })
	s.archiveIfLarge()
	if arcs, _ := source.Archives(logPath); len(arcs) != 0 {
		t.Fatal("archived below the limit")
	}
	s.cfg.ArchiveMB = 1
	s.archiveIfLarge()
	if arcs, _ := source.Archives(logPath); len(arcs) != 1 {
		t.Fatalf("not archived: %+v", s.archiver.err)
	}
}
