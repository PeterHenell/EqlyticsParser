package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

var archiveTime = time.Date(2026, 12, 30, 15, 32, 12, 0, time.Local)

func TestArchiveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	var want bytes.Buffer
	for i := 0; want.Len() < 9<<20; i++ { // three frames
		fmt.Fprintf(&want, "[Tue Aug 15 21:00:00 2023] You slash a rat for %d points of damage. %s\r\n", i, strings.Repeat("x", 100))
	}
	want.WriteString("no newline at the end")
	os.WriteFile(log, want.Bytes(), 0o644)
	id, _ := LogID(log)
	lines := collect(t, log, Position{})

	plain, err := MoveToArchive(log, archiveTime)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "archive", "eqlog_Bob_xegony.archived-20261230-153212.txt"); plain != want {
		t.Errorf("path %s, want %s", plain, want)
	}
	// The same second again must not overwrite the first archive.
	os.WriteFile(log, []byte("other\n"), 0o644)
	if p2, err := MoveToArchive(log, archiveTime); err != nil || p2 == plain {
		t.Errorf("second archive %s %v", p2, err)
	}
	packed, err := CompressArchive(plain)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(plain); !os.IsNotExist(err) {
		t.Errorf("plain file still there: %v", err)
	}
	r, err := Open(packed)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	r.Close()
	if err != nil || !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("content differs: %d bytes, want %d, %v", len(got), want.Len(), err)
	}
	if n, err := Size(packed); err != nil || n != int64(want.Len()) {
		t.Errorf("Size %d %v, want %d", n, err, want.Len())
	}
	if got, _ := LogID(packed); got != id {
		t.Errorf("log id changed from %s to %s", id, got)
	}
	if c, s, ok := CharacterServer(packed); !ok || c != "Bob" || s != "xegony" {
		t.Errorf("CharacterServer %q %q", c, s)
	}
	mid := lines[len(lines)/2]
	rest := collect(t, packed, Position{Offset: mid.End, LineNo: mid.No})
	if len(rest) != len(lines)-int(mid.No) || rest[0] != lines[mid.No] || rest[len(rest)-1] != lines[len(lines)-1] {
		t.Errorf("resume in an archive: %d lines, first %+v", len(rest), rest[0])
	}

	// Every frame stands alone and holds whole lines.
	raw, _ := os.ReadFile(packed)
	d, _ := zstd.NewReader(nil)
	defer d.Close()
	magic := []byte{0x28, 0xb5, 0x2f, 0xfd}
	frames := bytes.Count(raw, magic)
	if frames != 3 {
		t.Errorf("%d frames, want 3", frames)
	}
	second := bytes.Index(raw[4:], magic) + 4
	if first, err := d.DecodeAll(raw[:second], nil); err != nil || first[len(first)-1] != '\n' {
		t.Errorf("first frame does not end a line: %v", err)
	}

	arcs, err := Archives(log)
	if err != nil || len(arcs) != 2 {
		t.Fatalf("archives %+v %v", arcs, err)
	}
	// zstd leaves the size out of the header of a tiny frame.
	if _, err := CompressArchive(arcs[1].Path); err != nil {
		t.Fatal(err)
	}
	if arcs, _ := Archives(log); len(arcs) != 2 || arcs[1].Size != 6 || !arcs[1].Compressed {
		t.Errorf("tiny archive %+v", arcs)
	}
	if other, _ := Archives(filepath.Join(dir, "eqlog_Ann_xegony.txt")); len(other) != 0 {
		t.Errorf("another character's archives: %+v", other)
	}
}

func TestCompressWaitsForWriter(t *testing.T) {
	log := filepath.Join(t.TempDir(), "eqlog_Bob_xegony.txt")
	game, err := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	game.WriteString("one\n")
	plain, err := MoveToArchive(log, archiveTime)
	if err != nil {
		defer game.Close()
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		// Windows refuses the move; the game must not notice.
		if _, err := game.WriteString("two\n"); err != nil {
			t.Fatal(err)
		}
		if l := collect(t, log, Position{}); len(l) != 2 {
			t.Errorf("log after a refused move: %+v", l)
		}
		return
	}
	if _, err := CompressArchive(plain); !errors.Is(err, ErrInUse) {
		t.Fatalf("compressed a file the game writes to: %v", err)
	}
	game.WriteString("two\n")
	game.Close()
	packed, err := CompressArchive(plain)
	if err != nil {
		t.Fatal(err)
	}
	if l := collect(t, packed, Position{}); len(l) != 2 {
		t.Errorf("lines %+v", l)
	}
}

// The game keeps writing to the moved file, then starts a new log.
func TestFollowArchivedIntoNext(t *testing.T) {
	dir := t.TempDir()
	old, next := filepath.Join(dir, "old.txt"), filepath.Join(dir, "log.txt")
	write(t, old, "a\n", os.O_TRUNC)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan []Line, 100)
	go Read(ctx, old, Position{}, Options{Follow: true, Poll: 10 * time.Millisecond, Next: next}, out)
	follow(t, out, 1)
	write(t, old, "b\n", os.O_APPEND)
	if got := follow(t, out, 1); got[0].Text != "b" || got[0].No != 2 {
		t.Fatalf("got %+v", got)
	}
	write(t, next, "c\n", os.O_TRUNC)
	if got := follow(t, out, 1); got[0].Text != "c" || got[0].No != 1 || !got[0].Reset {
		t.Fatalf("got %+v", got)
	}
}

func TestFollowWaitsForFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log.txt")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan []Line, 100)
	go Read(ctx, p, Position{}, Options{Follow: true, Poll: 10 * time.Millisecond, Wait: true}, out)
	time.Sleep(30 * time.Millisecond)
	write(t, p, "a\n", os.O_TRUNC)
	if got := follow(t, out, 1); got[0].Text != "a" || got[0].No != 1 {
		t.Fatalf("got %+v", got)
	}
}
