package trigger

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Event is something to show or play, or a change of a running timer. Texts
// are final. Exactly one of the pointers is set.
type Event struct {
	At time.Time `json:"at"`
	// Trigger and TriggerName say where it comes from.
	Trigger     string  `json:"trigger"`
	TriggerName string  `json:"trigger_name"`
	Splash      *Splash `json:"splash,omitempty"`
	Sound       *Sound  `json:"sound,omitempty"`
	Speech      *Speech `json:"speech,omitempty"`
	// Timer is a timer that started, or started over.
	Timer *RunningTimer `json:"timer,omitempty"`
	// Stopped is a timer that ended or was removed.
	Stopped *RunningTimer `json:"stopped,omitempty"`
}

// RunningTimer is a timer bar.
type RunningTimer struct {
	ID    int64     `json:"id"`
	Name  string    `json:"name"`
	Color string    `json:"color,omitempty"`
	Kind  string    `json:"kind"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end,omitzero"` // zero for a stopwatch
}

// maxTimers caps the running timers of one trigger; the oldest goes first.
const maxTimers = 50

// maxSlow is how many lines an expression may time out on before its trigger
// stops until it is loaded again.
const maxSlow = 3

// Engine tests lines against the active triggers and keeps their timers. Its
// methods can be called from any goroutine.
type Engine struct {
	send func(Event)

	mu     sync.Mutex
	active []*activeTrigger
	timers []*timer
	nextID int64
	speed  float64

	character string // for {C}
}

type activeTrigger struct {
	*Trigger
	match *matcher
	early []*matcher
	slow  int
	count int    // running timers
	off   string // why it does not run
}

type timer struct {
	RunningTimer
	t      *activeTrigger
	caught captures
	warn   time.Time // zero = no warning to come
}

// NewEngine returns an engine without triggers. send gets the events in
// order; it must return quickly and not call the engine.
func NewEngine(send func(Event)) *Engine { return &Engine{send: send, speed: 1} }

// Load replaces the active triggers. Timers of triggers that are gone, or
// whose timer was edited, are removed; the others keep running.
func (e *Engine) Load(triggers []*Trigger, character string) error {
	var failed []string
	active := make([]*activeTrigger, 0, len(triggers))
	byID := map[string]*activeTrigger{}
	for _, t := range triggers {
		a := &activeTrigger{Trigger: t}
		var err error
		if a.match, err = compile(t.Pattern, character); err == nil && t.Timer != nil {
			for _, p := range t.Timer.EndEarly {
				m, perr := compile(p, character)
				if perr != nil {
					err = perr
					break
				}
				a.early = append(a.early, m)
			}
		}
		if err != nil {
			a.off = err.Error()
			failed = append(failed, t.Name+": "+a.off)
		}
		active = append(active, a)
		byID[t.ID] = a
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.active, e.character = active, character
	now := time.Now()
	e.stop(now, func(tm *timer) bool {
		a := byID[tm.t.ID]
		if a == nil || a.off != "" || a.Timer == nil || a.Timer.Kind != tm.Kind || a.Timer.Seconds != tm.t.Timer.Seconds {
			return true
		}
		tm.t = a
		a.count++
		return false
	})
	if len(failed) > 0 {
		return fmt.Errorf("triggers that cannot run: %s", strings.Join(failed, "; "))
	}
	return nil
}

// SetSpeed makes timers run faster, for a replay that does too.
func (e *Engine) SetSpeed(speed float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if speed <= 0 {
		speed = 1
	}
	e.speed = speed
}

// Reset removes all timers.
func (e *Engine) Reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stop(time.Now(), func(*timer) bool { return true })
}

// Timers returns the running timers, the one that ends first at the top.
func (e *Engine) Timers() []RunningTimer {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]RunningTimer, len(e.timers))
	for i, tm := range e.timers {
		out[i] = tm.RunningTimer
	}
	slices.SortStableFunc(out, func(a, b RunningTimer) int {
		if a.End.IsZero() != b.End.IsZero() {
			if b.End.IsZero() {
				return -1
			}
			return 1
		}
		return a.End.Compare(b.End)
	})
	return out
}

// Problem is a trigger that is on but does not run.
type Problem struct {
	Trigger string `json:"trigger"`
	Name    string `json:"name"`
	Reason  string `json:"reason"`
}

// State returns how many triggers run and which cannot.
func (e *Engine) State() (running int, problems []Problem) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, a := range e.active {
		if a.off == "" {
			running++
		} else {
			problems = append(problems, Problem{a.ID, a.Name, a.off})
		}
	}
	return running, problems
}

// Line tests a log line, without its timestamp, that was read at now.
func (e *Engine) Line(line string, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	lower := strings.ToLower(line)
	for _, a := range e.active {
		if a.off != "" {
			continue
		}
		// End timers first: one line can end a timer and start the next.
		if a.count > 0 {
			for _, m := range a.early {
				if c := e.test(a, m, line, lower); c != nil {
					e.stop(now, func(tm *timer) bool { return tm.t == a && tm.caught.agrees(c) })
				}
			}
		}
		c := e.test(a, a.match, line, lower)
		if c == nil {
			continue
		}
		e.act(a, &a.Actions, c, now)
		if a.Timer != nil {
			e.start(a, c, now)
		}
	}
}

func (e *Engine) test(a *activeTrigger, m *matcher, line, lower string) captures {
	c, err := m.match(line, lower)
	if err != nil {
		if a.slow++; a.slow >= maxSlow {
			a.off = err.Error()
			e.stop(time.Now(), func(tm *timer) bool { return tm.t == a })
		}
	}
	if c != nil {
		c["c"] = e.character
	}
	return c
}

// agrees reports whether the named texts both captured are the same.
func (c captures) agrees(other captures) bool {
	for k, v := range other {
		if k[0] >= '0' && k[0] <= '9' {
			continue
		}
		if w, ok := c[k]; ok && !strings.EqualFold(v, w) {
			return false
		}
	}
	return true
}

func (e *Engine) act(a *activeTrigger, what *Actions, c captures, now time.Time) {
	if what == nil {
		return
	}
	ev := Event{At: now, Trigger: a.ID, TriggerName: a.Name}
	if what.Splash != nil {
		s := *what.Splash
		s.Text = c.expand(s.Text)
		out := ev
		out.Splash = &s
		e.send(out)
	}
	if what.Sound != nil {
		s := *what.Sound
		out := ev
		out.Sound = &s
		e.send(out)
	}
	if what.Speech != nil {
		s := *what.Speech
		s.Text = c.expand(s.Text)
		out := ev
		out.Speech = &s
		e.send(out)
	}
}

func (e *Engine) start(a *activeTrigger, c captures, now time.Time) {
	name := a.Timer.Name
	if name == "" {
		name = a.Name
	}
	name = c.expand(name)
	mine := func(tm *timer) bool { return tm.t == a }
	same := func(tm *timer) bool { return tm.t == a && tm.Name == name }
	switch a.Timer.Again {
	case Restart:
		e.stop(now, same)
	case RestartAll:
		e.stop(now, mine)
	case Ignore:
		if slices.ContainsFunc(e.timers, same) {
			return
		}
	}
	if a.count >= maxTimers {
		oldest := e.timers[slices.IndexFunc(e.timers, mine)]
		e.stop(now, func(tm *timer) bool { return tm == oldest })
	}
	e.nextID++
	tm := &timer{t: a, caught: c, RunningTimer: RunningTimer{ID: e.nextID, Name: name, Color: a.Timer.Color, Kind: a.Timer.Kind}}
	e.timers = append(e.timers, tm)
	a.count++
	e.run(tm, now)
}

// run starts a timer's (next) round.
func (e *Engine) run(tm *timer, now time.Time) {
	spec := tm.t.Timer
	tm.Start, tm.End, tm.warn = now, time.Time{}, time.Time{}
	if spec.Kind != Stopwatch {
		tm.End = now.Add(e.duration(spec.Seconds))
		if spec.WarnAt > 0 && spec.WarnAt < spec.Seconds && spec.Warn != nil {
			tm.warn = tm.End.Add(-e.duration(spec.WarnAt))
		}
	}
	shown := tm.RunningTimer
	e.send(Event{At: now, Trigger: tm.t.ID, TriggerName: tm.t.Name, Timer: &shown})
}

func (e *Engine) duration(seconds float64) time.Duration {
	return time.Duration(seconds / e.speed * float64(time.Second))
}

// stop removes the timers that match, without their end actions.
func (e *Engine) stop(now time.Time, which func(*timer) bool) {
	e.timers = slices.DeleteFunc(e.timers, func(tm *timer) bool {
		if !which(tm) {
			return false
		}
		e.stopped(tm, now)
		return true
	})
}

func (e *Engine) stopped(tm *timer, now time.Time) {
	tm.t.count--
	shown := tm.RunningTimer
	e.send(Event{At: now, Trigger: tm.t.ID, TriggerName: tm.t.Name, Stopped: &shown})
}

// Tick runs the warnings and ends that are due at now, in the order they
// fell due, and returns when to call it next (zero = no timer needs it).
func (e *Engine) Tick(now time.Time) time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	for {
		var first *timer
		var due time.Time
		for _, tm := range e.timers {
			at := tm.End
			if !tm.warn.IsZero() {
				at = tm.warn
			}
			if !at.IsZero() && (first == nil || at.Before(due)) {
				first, due = tm, at
			}
		}
		if first == nil || due.After(now) {
			return due
		}
		if !first.warn.IsZero() {
			first.warn = time.Time{}
			e.act(first.t, first.t.Timer.Warn, first.caught, due)
			continue
		}
		e.act(first.t, first.t.Timer.End, first.caught, due)
		if first.Kind == Repeat && now.Sub(first.End) < first.End.Sub(first.Start) {
			e.run(first, first.End) // on time, however late this call is
			continue
		}
		if first.Kind == Repeat { // the computer slept
			e.run(first, now)
			continue
		}
		e.stop(due, func(tm *timer) bool { return tm == first })
	}
}
