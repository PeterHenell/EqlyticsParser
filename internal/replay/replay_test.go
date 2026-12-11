package replay

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunPacesLinesAndSkipsGaps(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	os.WriteFile(src, []byte(strings.Join([]string{
		"[Tue Aug 15 21:00:00 2023] You hit a rat for 1 point of damage.",
		"[Tue Aug 15 21:00:02 2023] You hit a rat for 2 points of damage.",
		"[Tue Aug 15 23:00:00 2023] Welcome to EverQuest!", // two hours later: skipped
		"[Tue Aug 15 23:00:01 2023] You hit a rat for 3 points of damage.",
	}, "\r\n")), 0o644)
	dst := filepath.Join(dir, "dst.txt")
	first, err := FirstTime(src)
	if err != nil {
		t.Fatal(err)
	}
	c := NewClock(first, 20) // 3 s of log time in about 150 ms
	begin := time.Now()
	if err := Run(context.Background(), src, dst, c); err != nil {
		t.Fatal(err)
	}
	took := time.Since(begin)
	if took < 100*time.Millisecond || took > 2*time.Second {
		t.Errorf("replay took %v", took)
	}
	b, _ := os.ReadFile(dst)
	if n := strings.Count(string(b), "\n"); n != 4 {
		t.Errorf("%d lines written: %q", n, b)
	}
	if now := c.Now(); now.Before(time.Date(2023, 8, 15, 23, 0, 1, 0, time.UTC)) {
		t.Errorf("clock %v did not jump the gap", now)
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	os.WriteFile(src, []byte("[Tue Aug 15 21:00:00 2023] a\n[Tue Aug 15 21:00:30 2023] b\n"), 0o644)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := Run(ctx, src, filepath.Join(dir, "dst.txt"), NewClock(time.Date(2023, 8, 15, 21, 0, 0, 0, time.UTC), 1))
	if err != context.DeadlineExceeded {
		t.Errorf("err %v", err)
	}
}
