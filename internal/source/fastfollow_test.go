package source

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A second reader that polls every 10 ms (the trigger reader) must not miss
// or repeat a line, nor block archiving, while the log is archived and
// compressed under it.
func TestFastFollowAcrossArchive(t *testing.T) {
	log := filepath.Join(t.TempDir(), "eqlog_Bob_xegony.txt")
	n := 0
	write := func() {
		t.Helper()
		f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		n++
		fmt.Fprintf(f, "line %d\n", n)
		f.Close()
	}
	write()
	from, err := EndPosition(log)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan []Line, 16)
	done := make(chan error, 1)
	go func() { done <- Read(ctx, log, from, Options{Follow: true, Poll: 10 * time.Millisecond}, out) }()
	defer func() { cancel(); <-done }()
	expect := func() {
		t.Helper()
		select {
		case b := <-out:
			if want := fmt.Sprintf("line %d", n); len(b) != 1 || b[0].Text != want {
				t.Fatalf("got %+v, want %q", b, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("line %d did not arrive", n)
		}
	}
	for range 3 {
		for range 20 {
			write()
			expect()
		}
		moved, err := MoveToArchive(log, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompressArchive(moved); err != nil {
			t.Fatal(err)
		}
		write() // the game starts a new log
		expect()
	}
}
