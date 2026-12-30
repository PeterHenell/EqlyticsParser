package trigger

import (
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// LogTest sums up a run over a log.
type LogTest struct {
	Lines   int           `json:"lines"`
	Files   int           `json:"files"`
	PerLine time.Duration `json:"per_line_ns"`
	// Problems are the triggers that cannot run or had to be stopped.
	Problems []Problem `json:"problems"`
}

// TestLog runs a log and its archives through the triggers, with the log's own
// clock. each gets the lines that did something, with what they did; line is
// "" for what a timer did in between.
func TestLog(ctx context.Context, triggers []*Trigger, log string, each func(at time.Time, line string, events []Event)) (LogTest, error) {
	var res LogTest
	var events []Event
	e := NewEngine(func(ev Event) { events = append(events, ev) })
	name, _, _ := source.CharacterServer(log)
	e.Load(triggers, name) // what cannot run is in State
	archives, err := source.Archives(log)
	if err != nil {
		return res, err
	}
	var files []string
	for _, a := range archives {
		files = append(files, a.Path)
	}
	if _, err := os.Stat(log); err == nil || len(files) == 0 {
		files = append(files, log)
	}
	res.Files = len(files)
	flush := func(at time.Time, line string) {
		if len(events) > 0 {
			each(at, line, events)
			events = nil
		}
	}
	var last time.Time
	var spent time.Duration
	for _, f := range files {
		in := make(chan []source.Line, 4)
		read := make(chan error, 1)
		go func() {
			read <- source.Read(ctx, f, source.Position{}, source.Options{}, in)
			close(in)
		}()
		for batch := range in {
			start := time.Now()
			for _, l := range batch {
				at, body, err := logline.Split(l.Text)
				if err != nil {
					continue
				}
				if at.Before(last) {
					at = last // the clock was set back
				}
				last = at
				e.Tick(at)
				flush(at, "")
				e.Line(body, at)
				flush(at, body)
				res.Lines++
			}
			spent += time.Since(start)
		}
		if err := <-read; err != nil {
			return res, err
		}
	}
	if res.Lines > 0 {
		res.PerLine = spent / time.Duration(res.Lines)
	}
	_, res.Problems = e.State()
	return res, nil
}

// LineTest is what a trigger's expression finds in one line.
type LineTest struct {
	Matches bool `json:"matches"`
	// Captured is what can be used in texts, by name.
	Captured []Capture `json:"captured"`
}

// Capture is one captured text.
type Capture struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// Preview tests one line, without its timestamp, and returns what t does for
// it. When the line does not match, texts keep their references.
func Preview(t *Trigger, line, character string) (LineTest, []Event, error) {
	res := LineTest{Captured: []Capture{}}
	if err := t.Validate(); err != nil {
		return res, nil, err
	}
	m, err := compile(t.Pattern, character)
	if err != nil {
		return res, nil, err
	}
	c, err := m.match(line, strings.ToLower(line))
	if err != nil {
		return res, nil, err
	}
	if c != nil {
		res.Matches = true
		for name, text := range c {
			if name != "0" {
				res.Captured = append(res.Captured, Capture{name, text})
			}
		}
		slices.SortFunc(res.Captured, func(a, b Capture) int {
			if len(a.Name) != len(b.Name) && isNumber(a.Name) && isNumber(b.Name) {
				return len(a.Name) - len(b.Name)
			}
			if a.Name < b.Name {
				return -1
			}
			return 1
		})
	} else {
		c = captures{}
	}
	c["c"] = character
	var events []Event
	e := NewEngine(func(ev Event) { events = append(events, ev) })
	a, now := &activeTrigger{Trigger: t}, time.Now()
	e.act(a, &t.Actions, c, now)
	if t.Timer != nil {
		e.start(a, c, now)
	}
	return res, events, nil
}

func isNumber(s string) bool { return s[0] >= '0' && s[0] <= '9' }
