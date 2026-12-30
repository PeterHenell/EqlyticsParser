package trigger

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// script plays lines at given seconds and writes down what the engine does.
type script struct {
	t    *testing.T
	e    *Engine
	t0   time.Time
	log  []string
	next time.Time
}

func newScript(t *testing.T, ts ...*Trigger) *script {
	s := &script{t: t, t0: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	s.e = NewEngine(func(ev Event) {
		what := ""
		switch {
		case ev.Splash != nil:
			what = "splash " + ev.Splash.Text
		case ev.Sound != nil:
			what = "sound " + ev.Sound.Name
		case ev.Speech != nil:
			what = "say " + ev.Speech.Text
		case ev.Timer != nil:
			what = "start " + ev.Timer.Name
		case ev.Stopped != nil:
			what = "stop " + ev.Stopped.Name
		}
		s.log = append(s.log, fmt.Sprintf("%g %s", ev.At.Sub(s.t0).Seconds(), what))
	})
	for _, tr := range ts {
		if tr.ID == "" {
			tr.ID = NewID()
		}
		if err := tr.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.e.Load(ts, "Anamorf"); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *script) at(sec float64, lines ...string) {
	now := s.t0.Add(time.Duration(sec * float64(time.Second)))
	s.e.Tick(now)
	for _, l := range lines {
		s.e.Line(l, now)
	}
}

func (s *script) want(want ...string) {
	s.t.Helper()
	if !slices.Equal(s.log, want) {
		s.t.Errorf("got\n  %s\nwant\n  %s", strings.Join(s.log, "\n  "), strings.Join(want, "\n  "))
	}
	s.log = nil
}

func splash(text string) *Actions { return &Actions{Splash: &Splash{Text: text}} }

func TestActionsInOrder(t *testing.T) {
	s := newScript(t, &Trigger{Name: "Rampage", Pattern: Pattern{Match: `^(?P<mob>.+) goes on a RAMPAGE!`},
		Actions: Actions{Splash: &Splash{Text: "RAMPAGE: ${mob}"}, Sound: &Sound{Name: "horn"}, Speech: &Speech{Text: "${mob} rampage"}}})
	s.at(1, "High Priest goes on a RAMPAGE!", "nothing")
	s.want("1 splash RAMPAGE: High Priest", "1 sound horn", "1 say High Priest rampage")
}

func TestCountdown(t *testing.T) {
	s := newScript(t, &Trigger{Name: "DT", Pattern: Pattern{Match: `begins casting Death Touch`},
		Timer: &Timer{Name: "Next DT", Kind: Countdown, Seconds: 45, Again: Restart, WarnAt: 5, Warn: splash("soon"), End: splash("now")}})
	s.at(0, "Cazic-Thule begins casting Death Touch.")
	s.at(39.9)
	s.want("0 start Next DT")
	s.at(40)
	s.want("40 splash soon")
	s.at(60) // late: events carry the time they were due
	s.want("45 splash now", "45 stop Next DT")
	if next := s.e.Tick(s.t0.Add(time.Hour)); !next.IsZero() {
		t.Errorf("still waiting for %v", next)
	}
	// Both fall due in one late tick.
	s.at(100, "x begins casting death touch")
	s.at(300)
	s.want("100 start Next DT", "140 splash soon", "145 splash now", "145 stop Next DT")
}

func TestMatchAgain(t *testing.T) {
	run := func(again string, want ...string) {
		t.Helper()
		s := newScript(t, &Trigger{Name: "Mez", Pattern: Pattern{Match: `^(?P<mob>.+) is mesmerized`},
			Timer: &Timer{Name: "${mob}", Kind: Countdown, Seconds: 10, Again: again}})
		s.at(0, "a rat is mesmerized")
		s.at(1, "a bat is mesmerized")
		s.at(2, "a rat is mesmerized")
		s.at(100)
		s.want(want...)
	}
	run(Restart, "0 start a rat", "1 start a bat", "2 stop a rat", "2 start a rat", "11 stop a bat", "12 stop a rat")
	run(RestartAll, "0 start a rat", "1 stop a rat", "1 start a bat", "2 stop a bat", "2 start a rat", "12 stop a rat")
	run(Ignore, "0 start a rat", "1 start a bat", "10 stop a rat", "11 stop a bat")
	run(Another, "0 start a rat", "1 start a bat", "2 start a rat", "10 stop a rat", "11 stop a bat", "12 stop a rat")
}

func TestEndEarly(t *testing.T) {
	s := newScript(t, &Trigger{Name: "Mez", Pattern: Pattern{Match: `^(?P<mob>.+) is mesmerized`},
		Timer: &Timer{Name: "${mob}", Kind: Countdown, Seconds: 10, Again: Restart, End: splash("broke"),
			EndEarly: []Pattern{{Match: `^(?P<mob>.+) has been awakened`}, {Match: `You have entered`, Plain: true}}}})
	s.at(0, "a rat is mesmerized", "a bat is mesmerized", "a cat is mesmerized")
	s.log = nil
	s.at(1, "A rat has been awakened by Bob")
	s.want("1 stop a rat") // only this one, and not its end action
	s.at(2, "You have entered The Arena.")
	s.want("2 stop a bat", "2 stop a cat")
}

func TestEndAndStartOnOneLine(t *testing.T) {
	s := newScript(t, &Trigger{Name: "Zone", Pattern: Pattern{Match: `^You have entered (.+)\.`},
		Timer: &Timer{Name: "${1}", Kind: Countdown, Seconds: 600, Again: RestartAll, EndEarly: []Pattern{{Match: `^You have entered`}}}})
	s.at(0, "You have entered The Arena.")
	s.at(1, "You have entered Befallen.")
	s.want("0 start The Arena", "1 stop The Arena", "1 start Befallen")
}

func TestRepeatAndStopwatch(t *testing.T) {
	s := newScript(t,
		&Trigger{Name: "Waves", Pattern: Pattern{Match: `go`}, Timer: &Timer{Kind: Repeat, Seconds: 10, Again: Ignore, End: splash("wave"), EndEarly: []Pattern{{Match: `done`}}}},
		&Trigger{Name: "Fight", Pattern: Pattern{Match: `go`}, Timer: &Timer{Kind: Stopwatch, Again: Ignore, EndEarly: []Pattern{{Match: `done`}}}})
	s.at(0, "go")
	s.at(10.5)
	s.at(20.5)
	s.want("0 start Waves", "0 start Fight", "10 splash wave", "10 start Waves", "20 splash wave", "20 start Waves")
	if tm := s.e.Timers(); len(tm) != 2 || tm[0].Name != "Waves" || !tm[1].End.IsZero() {
		t.Errorf("timers = %+v", tm)
	}
	s.at(4000) // the computer slept: one wave, not hundreds
	s.want("30 splash wave", "4000 start Waves")
	s.at(4001, "done")
	s.want("4001 stop Waves", "4001 stop Fight")
}

func TestLoadKeepsAndRemovesTimers(t *testing.T) {
	mk := func(id string, sec float64) *Trigger {
		return &Trigger{ID: id, Name: id, Pattern: Pattern{Match: `go`}, Timer: &Timer{Kind: Countdown, Seconds: sec, Again: Restart}}
	}
	s := newScript(t, mk("a", 10), mk("b", 10), mk("c", 10))
	s.at(0, "go")
	s.log = nil
	renamed := mk("a", 10)
	renamed.Name = "A"
	if err := s.e.Load([]*Trigger{renamed, mk("c", 20)}, "Anamorf"); err != nil {
		t.Fatal(err)
	}
	if len(s.log) != 2 { // b is off, c was edited
		t.Errorf("events %v", s.log)
	}
	if tm := s.e.Timers(); len(tm) != 1 || tm[0].Name != "a" {
		t.Errorf("timers %+v", tm)
	}
}

func TestTimerCap(t *testing.T) {
	s := newScript(t, &Trigger{Name: "x", Pattern: Pattern{Match: `go`}, Timer: &Timer{Kind: Stopwatch, Again: Another}})
	for range maxTimers + 20 {
		s.at(0, "go")
	}
	if n := len(s.e.Timers()); n != maxTimers {
		t.Errorf("%d timers", n)
	}
}

// The whole way from the file: the delay stays within the target, and
// archiving the log loses and repeats nothing.
func TestRunFollowsLog(t *testing.T) {
	log := filepath.Join(t.TempDir(), "eqlog_Anamorf_aradune.txt")
	write := func(body string) {
		t.Helper()
		f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		fmt.Fprintf(f, "[%s] %s\r\n", time.Now().Format(logline.Layout), body)
	}
	write("ping before the start")
	pos, err := source.EndPosition(log)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 100)
	e := NewEngine(func(ev Event) { got <- ev.Splash.Text })
	if err := e.Load([]*Trigger{{ID: "p", Name: "Ping", Pattern: Pattern{Match: `^ping (.+)`}, Actions: *splash("${1}")}}, "Anamorf"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx, log, pos) }()
	defer func() { cancel(); <-done }()
	var delays []time.Duration
	for i := range 120 {
		if i%40 == 39 {
			if _, err := source.MoveToArchive(log, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		want := fmt.Sprint(i)
		start := time.Now()
		write("ping " + want)
		select {
		case s := <-got:
			if s != want {
				t.Fatalf("got %q, want %q", s, want)
			}
			delays = append(delays, time.Since(start))
		case <-time.After(5 * time.Second):
			t.Fatalf("line %d did not arrive", i)
		}
	}
	slices.Sort(delays)
	p95 := delays[len(delays)*95/100]
	t.Logf("from writing to the event: median %v, 95%% %v, worst %v", delays[len(delays)/2], p95, delays[len(delays)-1])
	if p95 > 50*time.Millisecond {
		t.Errorf("95%% of lines took up to %v, more than 50 ms", p95)
	}
}

func TestRunEndsTimers(t *testing.T) {
	log := filepath.Join(t.TempDir(), "eqlog_Anamorf_aradune.txt")
	os.WriteFile(log, []byte("["+time.Now().Format(logline.Layout)+"] go\n"), 0o644)
	got := make(chan Event, 10)
	e := NewEngine(func(ev Event) { got <- ev })
	e.Load([]*Trigger{{ID: "a", Name: "a", Pattern: Pattern{Match: `go`}, Timer: &Timer{Kind: Countdown, Seconds: 0.3, Again: Restart}}}, "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go e.Run(ctx, log, source.Position{})
	start := (<-got).Timer
	select {
	case ev := <-got:
		if late := time.Since(start.End); ev.Stopped == nil || late < 0 || late > 100*time.Millisecond {
			t.Errorf("%+v, %v late", ev, late)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the timer did not end")
	}
}
