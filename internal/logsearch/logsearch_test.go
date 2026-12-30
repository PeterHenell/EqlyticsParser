package logsearch

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

const stamp = "[Tue Aug 15 21:41:03 2023] "

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// compress makes a .zst archive the way archiving does: one frame per about
// size bytes, cut after a line end.
func compress(t *testing.T, text string, size int) string {
	t.Helper()
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []byte
	for len(text) > 0 {
		n := len(text)
		if size < n {
			if i := strings.IndexByte(text[size:], '\n'); i >= 0 {
				n = size + i + 1
			}
		}
		out = enc.EncodeAll([]byte(text[:n]), out)
		text = text[n:]
	}
	return string(out)
}

func texts(ls []Line) (out []string) {
	for _, l := range ls {
		out = append(out, l.Text)
	}
	return
}

func TestTerms(t *testing.T) {
	for q, want := range map[string]string{
		`Fire  OPAL fire`:     "fire|opal",
		`"tells you" Opal`:    "tells you|opal",
		`" "`:                 "",
		`say "unfinished quo`: "say|unfinished quo",
	} {
		if got := strings.Join(Terms(q), "|"); got != want {
			t.Errorf("%s: %q, want %q", q, got, want)
		}
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	for _, n := range []string{
		"eqlog_Bob_xegony.archived-20240301-100000.txt",
		"eqlog_Bob_xegony.archived-20230301-100000.txt.zst",
		"eqlog_Bob_xegony.archived-20230301-100000.txt",       // being compressed
		"eqlog_Bob_xegony.archived-20240301-100000-2.txt.zst", // same second
		"eqlog_Bob_xegony.archived-20250301-100000.zst.tmp",
		"eqlog_Bobby_xegony.archived-20230301-100000.txt",
		"eqlog_Bob_xegony_old.txt",
	} {
		write(t, filepath.Join(dir, "archive", n), "x")
	}
	names := func() (s []string) {
		files, err := Files(log)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			s = append(s, filepath.Base(f))
		}
		return
	}
	archives := "eqlog_Bob_xegony.archived-20230301-100000.txt.zst eqlog_Bob_xegony.archived-20240301-100000.txt eqlog_Bob_xegony.archived-20240301-100000-2.txt.zst"
	if got := strings.Join(names(), " "); got != archives {
		t.Errorf("no live log: %s", got)
	}
	write(t, log, "x")
	if got := strings.Join(names(), " "); got != archives+" eqlog_Bob_xegony.txt" {
		t.Errorf("got %s", got)
	}
}

// Every line must be found once, whatever chunk it is in or cuts through, and
// the same way in a plain log and in an archive.
func TestSearchAcrossChunks(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	var b strings.Builder
	var offsets []int64
	for b.Len() < 2*chunkSize+chunkSize/2 {
		// "Needle N." lines of random length, so that some cross a chunk.
		offsets = append(offsets, int64(b.Len()))
		fmt.Fprintf(&b, "%sNeedle %d. %s\r\n", stamp, len(offsets), strings.Repeat("x", rnd.Intn(3000)))
	}
	// One line longer than a chunk, one that starts a chunk, no final newline.
	offsets = append(offsets, int64(b.Len()))
	next := (int64(b.Len())/chunkSize + 2) * chunkSize
	head := fmt.Sprintf("%sNeedle %d. ", stamp, len(offsets))
	b.WriteString(head + strings.Repeat("y", int(next)-b.Len()-len(head)-1) + "\n")
	offsets = append(offsets, int64(b.Len()))
	fmt.Fprintf(&b, "%sNEEDLE %d. end", stamp, len(offsets))
	text := b.String()

	dir := t.TempDir()
	plain, zst := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt.zst")
	write(t, plain, text)
	write(t, zst, compress(t, text, 1<<20))
	for _, p := range []string{plain, zst} {
		r, err := Search(context.Background(), []string{p}, "needle", MaxLimit)
		if err != nil {
			t.Fatal(err)
		}
		if r.Total != len(offsets) || len(r.Matches) != len(offsets) || r.Bytes != int64(len(text)) {
			t.Fatalf("%s: total %d, %d matches, %d bytes; want %d lines, %d bytes", p, r.Total, len(r.Matches), r.Bytes, len(offsets), len(text))
		}
		for i, m := range r.Matches {
			no := len(offsets) - i
			if m.Offset != offsets[no-1] || !strings.HasPrefix(strings.ToLower(m.Text), fmt.Sprintf("needle %d.", no)) {
				t.Fatalf("%s: match %d is %q at %d", p, i, m.Text[:20], m.Offset)
			}
		}
		// A limit keeps the newest and still counts all.
		if r, err = Search(context.Background(), []string{p}, "needle", 7); err != nil || r.Total != len(offsets) || len(r.Matches) != 7 || r.Matches[6].Offset != offsets[len(offsets)-7] {
			t.Fatalf("%s: limited: %v", p, err)
		}
		// The lines around every line near a chunk border, and at both ends.
		for i, off := range offsets {
			if i > 3 && i < len(offsets)-4 && i%1000 != 0 && off%chunkSize > 6000 && off%chunkSize < chunkSize-6000 {
				continue
			}
			lines, at, err := Context([]string{p}, filepath.Base(p), off, 3)
			if err != nil {
				t.Fatal(err)
			}
			if at != min(i, 3) || len(lines) != at+1+min(3, len(offsets)-1-i) || lines[at].Offset != off || lines[0].Offset != offsets[i-at] {
				t.Fatalf("%s: context of line %d: %d lines, index %d", p, i, len(lines), at)
			}
		}
	}
}

func TestSearchTermsAndArchives(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	old := "eqlog_Bob_xegony.archived-20230901-100000.txt.zst"
	write(t, filepath.Join(dir, "archive", old), compress(t, stamp+"Ann tells you, 'selling Fire Opal'\n"+stamp+"Bob slashes a rat.\n", 10))
	write(t, log, stamp+"opal of fire\n"+stamp+"no gem\nbroken fire opal line\n")
	files, err := Files(log)
	if err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string][]string{
		"FIRE opal":      {"broken fire opal line", "opal of fire", "Ann tells you, 'selling Fire Opal'"},
		`"fire opal"`:    {"broken fire opal line", "Ann tells you, 'selling Fire Opal'"},
		"21:41:03 slash": {"Bob slashes a rat."},
		"gem rat":        nil,
	} {
		r, err := Search(context.Background(), files, q, 10)
		if err != nil {
			t.Fatal(err)
		}
		if got := texts(r.Matches); strings.Join(got, "|") != strings.Join(want, "|") || r.Total != len(want) {
			t.Errorf("%s: %q", q, got)
		}
	}
	if _, err := Search(context.Background(), files, "  ", 10); !errors.Is(err, ErrEmptyQuery) {
		t.Errorf("empty query: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Search(ctx, files, "fire", 10); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	// Only listed files and real line starts.
	for name, off := range map[string]int64{"../secret": 0, old: 3, filepath.Base(log): 1 << 40} {
		if _, _, err := Context(files, name, off, 5); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s@%d: %v", name, off, err)
		}
	}
}

func TestDamagedArchive(t *testing.T) {
	text := strings.Repeat(stamp+"Bob slashes a rat.\n", 100)
	whole := compress(t, text, 1000)
	for name, data := range map[string]string{"cut": whole[:len(whole)-9], "junk": whole + "junk", "text": text} {
		p := filepath.Join(t.TempDir(), "a.txt.zst")
		write(t, p, data)
		if _, err := Search(context.Background(), []string{p}, "rat", 10); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
