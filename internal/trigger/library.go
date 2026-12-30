// Package trigger watches log lines for the player's own expressions and
// answers with countdown timers, splash texts, sounds and speech.
//
// The library is one tree of folders with triggers, shared by all characters
// (triggers.json). Which of them are on belongs to each character
// (characters.json). An Engine runs the ones that are on; it draws and plays
// nothing itself but sends Events.
package trigger

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Library is the content of triggers.json. Root holds the top-level folders
// and triggers; its own ID and Name are empty.
type Library struct {
	Format int    `json:"format"`
	Root   Folder `json:"root"`
}

// Format is the version of triggers.json, characters.json and packs.
const Format = 1

// Folder groups triggers and other folders.
type Folder struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Comment string `json:"comment,omitempty"`
	// On is the switch of a character that has not made a choice.
	On       bool       `json:"on"`
	Folders  []*Folder  `json:"folders,omitempty"`
	Triggers []*Trigger `json:"triggers,omitempty"`
}

// Pattern is an expression that is tested against a log line without its
// timestamp, ignoring upper and lower case unless CaseSensitive is set.
// Go's regular expressions are used when they accept it, otherwise .NET's.
//
// {C} stands for the character's name, {S}, {S1}, {S2}... for any text and
// {N}, {N1}, {N2}... for a number, as in GINA.
type Pattern struct {
	Match string `json:"match"`
	// Plain makes Match ordinary text that may be anywhere in the line.
	Plain         bool `json:"plain,omitempty"`
	CaseSensitive bool `json:"case_sensitive,omitempty"`
}

// Actions is what a match, a timer's warning or a timer's end does. Texts can
// use what the expression captured: ${name}, ${1}, {S}, {N} and {C}.
type Actions struct {
	Splash *Splash `json:"splash,omitempty"`
	Sound  *Sound  `json:"sound,omitempty"`
	Speech *Speech `json:"speech,omitempty"`
}

// Splash is large text shown for a few seconds.
type Splash struct {
	Text    string  `json:"text"`
	Color   string  `json:"color,omitempty"` // #rrggbb
	Size    int     `json:"size,omitempty"`  // text height in pixels at 1080p
	Seconds float64 `json:"seconds,omitempty"`
}

// Sound is a built-in sound (Name) or a file in the sounds folder (File).
type Sound struct {
	Name   string `json:"name,omitempty"`
	File   string `json:"file,omitempty"`
	Volume int    `json:"volume,omitempty"` // percent, 0 = 100
}

// Sounds are the built-in ones.
var Sounds = []string{"chime", "bell", "alarm", "horn", "tick", "success"}

// Speech is text read aloud.
type Speech struct {
	Text string `json:"text"`
	// Interrupt stops what is being said.
	Interrupt bool `json:"interrupt,omitempty"`
}

// Trigger reacts to one expression.
type Trigger struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Comment string `json:"comment,omitempty"`
	// On is the switch of a character that has not made a choice.
	On bool `json:"on"`
	Pattern
	Actions
	Timer *Timer `json:"timer,omitempty"`
}

// Timer kinds.
const (
	Countdown = "countdown" // runs once
	Repeat    = "repeat"    // starts over each time it ends
	Stopwatch = "stopwatch" // counts up until an EndEarly expression matches
)

// What a match does when a timer of the trigger already runs.
const (
	Restart    = "restart"     // restart the one with the same name; other names get their own
	RestartAll = "restart_all" // replace all of the trigger's timers
	Ignore     = "ignore"      // keep the running one
	Another    = "another"     // start one more
)

// Timer is the bar a match starts.
type Timer struct {
	Name    string  `json:"name,omitempty"` // "" = the trigger's name
	Kind    string  `json:"kind"`
	Seconds float64 `json:"seconds,omitempty"`
	Again   string  `json:"again"`
	Color   string  `json:"color,omitempty"`
	// WarnAt runs Warn when this many seconds remain.
	WarnAt float64  `json:"warn_at,omitempty"`
	Warn   *Actions `json:"warn,omitempty"`
	End    *Actions `json:"end,omitempty"`
	// EndEarly expressions remove the timer without running End. One that
	// captures a name the trigger captured too (such as mob) only removes
	// timers that were started with the same text.
	EndEarly []Pattern `json:"end_early,omitempty"`
}

// Limits keep a broken or hostile pack from hurting the app.
const (
	maxItems   = 20000
	maxDepth   = 32
	maxText    = 4000
	maxSeconds = 7 * 24 * 3600
)

var (
	idRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	fileRe  = regexp.MustCompile(`(?i)^[^/\\:*?"<>|\x00-\x1f]{1,150}\.(wav|mp3|ogg)$`)
)

// NewID returns a random identifier for a folder or trigger.
func NewID() string {
	var b [8]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Validate checks the whole library, including that every expression compiles.
func (l *Library) Validate() error {
	if l.Format > Format {
		return fmt.Errorf("made by a newer Eqlytics (format %d); update to open it", l.Format)
	}
	return validate(&l.Root)
}

func validate(root *Folder) error {
	seen := map[string]bool{}
	id := func(id, name string) error {
		if !idRe.MatchString(id) {
			return fmt.Errorf("%q: bad id %q", name, id)
		}
		if seen[id] {
			return fmt.Errorf("%q: id %s is used twice", name, id)
		}
		seen[id] = true
		if len(seen) > maxItems {
			return fmt.Errorf("more than %d triggers and folders", maxItems)
		}
		if strings.TrimSpace(name) == "" || len(name) > maxText {
			return fmt.Errorf("%s: a name is missing or too long", id)
		}
		return nil
	}
	var walk func(f *Folder, depth int) error
	walk = func(f *Folder, depth int) error {
		if depth > maxDepth {
			return fmt.Errorf("folders are nested more than %d deep", maxDepth)
		}
		for _, t := range f.Triggers {
			if t == nil {
				return errors.New("an empty trigger")
			}
			if err := id(t.ID, t.Name); err != nil {
				return err
			}
			if err := t.Validate(); err != nil {
				return fmt.Errorf("%s: %w", t.Name, err)
			}
		}
		for _, s := range f.Folders {
			if s == nil {
				return errors.New("an empty folder")
			}
			if err := id(s.ID, s.Name); err != nil {
				return err
			}
			if err := walk(s, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root, 0)
}

// Validate checks one trigger.
func (t *Trigger) Validate() error {
	if err := t.Pattern.validate(); err != nil {
		return err
	}
	if err := t.Actions.validate(); err != nil {
		return err
	}
	tm := t.Timer
	if tm == nil {
		return nil
	}
	switch tm.Kind {
	case Countdown, Repeat:
		if !(tm.Seconds >= 0.1 && tm.Seconds <= maxSeconds) {
			return errors.New("a timer must last between 0.1 seconds and 7 days")
		}
	case Stopwatch:
	default:
		return fmt.Errorf("unknown timer kind %q", tm.Kind)
	}
	if !slices.Contains([]string{Restart, RestartAll, Ignore, Another}, tm.Again) {
		return fmt.Errorf("unknown timer setting again=%q", tm.Again)
	}
	if !(tm.WarnAt >= 0 && tm.WarnAt <= maxSeconds) {
		return errors.New("the timer's warning time is out of range")
	}
	if err := checkLook(tm.Name, tm.Color); err != nil {
		return err
	}
	for _, a := range []*Actions{tm.Warn, tm.End} {
		if a != nil {
			if err := a.validate(); err != nil {
				return err
			}
		}
	}
	for _, p := range tm.EndEarly {
		if err := p.validate(); err != nil {
			return fmt.Errorf("end early: %w", err)
		}
	}
	return nil
}

func (p Pattern) validate() error {
	if p.Match == "" {
		return errors.New("the expression is empty")
	}
	if len(p.Match) > maxText {
		return errors.New("the expression is too long")
	}
	_, err := compile(p, "")
	return err
}

func (a *Actions) validate() error {
	if s := a.Splash; s != nil {
		if err := checkLook(s.Text, s.Color); err != nil {
			return err
		}
		if s.Size < 0 || s.Size > 500 || !(s.Seconds >= 0 && s.Seconds <= 3600) {
			return errors.New("the splash's size or time is out of range")
		}
	}
	if s := a.Sound; s != nil {
		switch {
		case s.Volume < 0 || s.Volume > 100:
			return errors.New("volume must be between 0 and 100")
		case (s.Name == "") == (s.File == ""):
			return errors.New("a sound needs either a built-in name or a file")
		case s.Name != "" && !slices.Contains(Sounds, s.Name):
			return fmt.Errorf("there is no built-in sound %q", s.Name)
		case s.File != "" && !fileRe.MatchString(s.File):
			return fmt.Errorf("%q is not the name of a WAV, MP3 or Ogg file", s.File)
		}
	}
	if s := a.Speech; s != nil {
		return checkLook(s.Text, "")
	}
	return nil
}

func checkLook(text, color string) error {
	if len(text) > maxText {
		return errors.New("a text is too long")
	}
	if color != "" && !colorRe.MatchString(color) {
		return fmt.Errorf("%q is not a color like #ff8800", color)
	}
	return nil
}

// actions returns every Actions of the trigger.
func (t *Trigger) actions() []*Actions {
	out := []*Actions{&t.Actions}
	if t.Timer != nil {
		for _, a := range []*Actions{t.Timer.Warn, t.Timer.End} {
			if a != nil {
				out = append(out, a)
			}
		}
	}
	return out
}

// Walk calls fn for f, every folder below it and their triggers, with the
// folders above from the top down. Exactly one of fn's folder and trigger is
// set.
func (f *Folder) Walk(fn func(above []*Folder, folder *Folder, t *Trigger)) {
	var walk func(f *Folder, above []*Folder)
	walk = func(f *Folder, above []*Folder) {
		fn(above, f, nil)
		inside := append(slices.Clip(above), f)
		for _, t := range f.Triggers {
			fn(inside, nil, t)
		}
		for _, s := range f.Folders {
			walk(s, inside)
		}
	}
	walk(f, nil)
}

// Find returns the folder or trigger with the id and the folder that holds
// it. "" is the root.
func (l *Library) Find(id string) (parent, folder *Folder, t *Trigger) {
	l.Root.Walk(func(above []*Folder, f *Folder, tr *Trigger) {
		if f != nil && f.ID != id || tr != nil && tr.ID != id {
			return
		}
		folder, t = f, tr
		if len(above) > 0 {
			parent = above[len(above)-1]
		}
	})
	return parent, folder, t
}

// Move puts the folders and triggers with the ids into the folder with id
// into ("" = the top level). When one of them cannot be moved, none is.
func (l *Library) Move(ids []string, into string) error {
	_, dst, _ := l.Find(into)
	if dst == nil {
		return fmt.Errorf("there is no folder %q", into)
	}
	for _, id := range ids {
		_, f, t := l.Find(id)
		if id == "" || f == nil && t == nil {
			return fmt.Errorf("there is no trigger or folder %q", id)
		}
		inside := false
		if f != nil {
			f.Walk(func(_ []*Folder, g *Folder, _ *Trigger) { inside = inside || g == dst })
		}
		if inside {
			return fmt.Errorf("%q cannot be moved into itself", f.Name)
		}
	}
	for _, id := range ids {
		_, f, t := l.Find(id)
		l.Remove(id)
		if f != nil {
			dst.Folders = append(dst.Folders, f)
		} else {
			dst.Triggers = append(dst.Triggers, t)
		}
	}
	return nil
}

// Remove deletes a trigger, or a folder with everything in it.
func (l *Library) Remove(id string) bool {
	parent, f, t := l.Find(id)
	if parent == nil {
		return false
	}
	parent.Folders = slices.DeleteFunc(parent.Folders, func(x *Folder) bool { return x == f })
	parent.Triggers = slices.DeleteFunc(parent.Triggers, func(x *Trigger) bool { return x == t })
	return true
}
