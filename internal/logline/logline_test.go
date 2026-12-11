package logline

import (
	"testing"
	"time"
)

func TestSplit(t *testing.T) {
	ts, body, err := Split("[Mon Feb 07 21:36:36 2022] Quelthalis crushes a rat for 1 point of damage.\r\n")
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2022, 2, 7, 21, 36, 36, 0, time.UTC)
	if !ts.Equal(want) {
		t.Errorf("ts = %v, want %v", ts, want)
	}
	if body != "Quelthalis crushes a rat for 1 point of damage." {
		t.Errorf("body = %q", body)
	}
}

func TestSplitMalformed(t *testing.T) {
	for _, l := range []string{
		"",
		"no timestamp at all",
		"[Mon Feb 07 21:36:36 2022]",
		"[Xyz Feb 07 21:36:36 2022] body",
		"[Mon Feb 07 21:36:36 2022]body",
		"ing a lot of text that was cut in half by a crash",
	} {
		if _, _, err := Split(l); err == nil {
			t.Errorf("Split(%q): expected error", l)
		}
	}
}
