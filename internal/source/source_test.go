package source

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func collect(t *testing.T, path string, from Position) []Line {
	t.Helper()
	out := make(chan []Line, 100)
	if err := Read(context.Background(), path, from, Options{}, out); err != nil {
		t.Fatal(err)
	}
	close(out)
	var all []Line
	for b := range out {
		all = append(all, b...)
	}
	return all
}

func write(t *testing.T, path, s string, flag int) {
	t.Helper()
	f, err := os.OpenFile(path, flag|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestReadAndResume(t *testing.T) {
	p := filepath.Join(t.TempDir(), "eqlog_Bob_xegony.txt")
	write(t, p, "one\r\ntwo\r\nthree", os.O_TRUNC)
	lines := collect(t, p, Position{})
	if len(lines) != 3 || lines[0].Text != "one" || lines[1].Text != "two" || lines[2].Text != "three" {
		t.Fatalf("lines = %+v", lines)
	}
	if lines[1].No != 2 || lines[1].End != 10 {
		t.Errorf("line 2 = %+v, want No 2 End 10", lines[1])
	}
	rest := collect(t, p, Position{Offset: lines[0].End, LineNo: lines[0].No})
	if len(rest) != 2 || rest[0].Text != "two" || rest[0].No != 2 {
		t.Errorf("resume = %+v", rest)
	}
	// Saved position beyond the end (file was replaced by a shorter one).
	again := collect(t, p, Position{Offset: 999, LineNo: 50})
	if len(again) != 3 || !again[0].Reset || again[0].No != 1 {
		t.Errorf("past-end resume = %+v", again)
	}
}

func TestEndPosition(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log.txt")
	write(t, p, "a\nbb\nccc", os.O_TRUNC)
	pos, err := EndPosition(p)
	if err != nil {
		t.Fatal(err)
	}
	if pos != (Position{Offset: 5, LineNo: 2}) {
		t.Errorf("EndPosition = %+v, want {5 2} (partial last line excluded)", pos)
	}
}

func TestLogIDAndName(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "eqlog_Anamorf_aradune_20230827_202046.txt")
	write(t, p, "[Tue Aug 15 21:41:03 2023] first\n", os.O_TRUNC)
	a, _ := LogID(p)
	write(t, p, "[Tue Aug 15 21:41:04 2023] second\n", os.O_APPEND)
	b, _ := LogID(p)
	if a != b || len(a) != 16 {
		t.Errorf("LogID changed on append: %s %s", a, b)
	}
	write(t, p, "[Wed Aug 16 10:00:00 2023] new\n", os.O_TRUNC)
	if c, _ := LogID(p); c == a {
		t.Error("LogID unchanged after truncation")
	}
	c, s, ok := CharacterServer(p)
	if !ok || c != "Anamorf" || s != "aradune" {
		t.Errorf("CharacterServer = %q %q %v", c, s, ok)
	}
	if _, _, ok := CharacterServer("notes.txt"); ok {
		t.Error("CharacterServer accepted notes.txt")
	}
}

// follow reads until n lines arrived (idle markers ignored).
func follow(t *testing.T, lines <-chan []Line, n int) []Line {
	t.Helper()
	var got []Line
	deadline := time.After(5 * time.Second)
	for len(got) < n {
		select {
		case b := <-lines:
			got = append(got, b...)
		case <-deadline:
			t.Fatalf("timeout: got %d of %d lines: %+v", len(got), n, got)
		}
	}
	return got
}

func TestFollow(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "log.txt")
	write(t, p, "l1\n", os.O_TRUNC)
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan []Line, 100)
	done := make(chan error, 1)
	go func() {
		done <- Read(ctx, p, Position{}, Options{Follow: true, Poll: 10 * time.Millisecond, IdleMarkers: true}, out)
	}()

	if got := follow(t, out, 1); got[0].Text != "l1" {
		t.Fatalf("got %+v", got)
	}
	// A line written in two parts is delivered once, complete.
	write(t, p, "l2 first half", os.O_APPEND)
	time.Sleep(50 * time.Millisecond)
	write(t, p, " second half\n", os.O_APPEND)
	if got := follow(t, out, 1); got[0].Text != "l2 first half second half" || got[0].No != 2 {
		t.Fatalf("got %+v", got)
	}
	// Truncate in place: restart at line 1 with Reset.
	write(t, p, "n1\n", os.O_TRUNC)
	if got := follow(t, out, 1); got[0].Text != "n1" || got[0].No != 1 || !got[0].Reset {
		t.Fatalf("after truncate got %+v", got)
	}
	// Rotate: move the file away and create a new one at the same path.
	write(t, p, "n2\n", os.O_APPEND)
	follow(t, out, 1)
	if err := os.Rename(p, filepath.Join(dir, "old.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, p, "r1\nr2\n", os.O_TRUNC)
	got := follow(t, out, 2)
	if got[0].Text != "r1" || !got[0].Reset || got[1].No != 2 {
		t.Fatalf("after rotate got %+v", got)
	}
	cancel()
	if err := <-done; err != context.Canceled {
		t.Errorf("Read returned %v", err)
	}
}
