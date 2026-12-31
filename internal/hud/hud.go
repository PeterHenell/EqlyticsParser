package hud

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/overlay"
	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

// frame is the time between two pictures while a timer runs.
const frame = 100 * time.Millisecond

// lookAgain is how often monitors are looked up, and how long to wait after
// an error.
const lookAgain = 10 * time.Second

// HUD owns the overlay windows.
type HUD struct {
	timers func() []trigger.RunningTimer
	poke   chan struct{}

	mu       sync.Mutex
	layout   Layout
	splashes []splash
	samples  []sample
	monitors []overlay.Monitor
	err      error

	// For tests.
	open func(overlay.Options) (overlay.Window, error)
	look func() ([]overlay.Monitor, error)
	drew func(what string, img *image.RGBA)
}

// New creates a HUD that shows what timers returns, in that order.
func New(timers func() []trigger.RunningTimer) *HUD {
	return &HUD{timers: timers, poke: make(chan struct{}, 1), layout: DefaultLayout(), open: overlay.New, look: overlay.Monitors}
}

func (h *HUD) wake() {
	select {
	case h.poke <- struct{}{}:
	default:
	}
}

// Handle takes an event from the engine. It returns at once.
func (h *HUD) Handle(ev trigger.Event) {
	if ev.Splash != nil {
		h.splash(*ev.Splash, time.Now())
	}
	if ev.Splash != nil || ev.Timer != nil || ev.Stopped != nil {
		h.wake()
	}
}

func (h *HUD) splash(s trigger.Splash, now time.Time) {
	s.Text = strings.Join(strings.Fields(s.Text), " ")
	if s.Text == "" {
		return
	}
	stay := time.Duration(s.Seconds * float64(time.Second))
	if stay <= 0 {
		stay = defaultStay
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	// The same text again starts over instead of filling the screen.
	h.splashes = slices.DeleteFunc(h.splashes, func(o splash) bool { return o.Text == s.Text })
	h.splashes = append(h.splashes, splash{s, now.Add(stay)})
	if n := len(h.splashes) - maxSplashes; n > 0 {
		h.splashes = slices.Delete(h.splashes, 0, n)
	}
}

// SetLayout moves the overlays or turns them off.
func (h *HUD) SetLayout(l Layout) {
	h.mu.Lock()
	h.layout = l
	h.mu.Unlock()
	h.wake()
}

// Clear removes the splashes, for a change of character.
func (h *HUD) Clear() {
	h.mu.Lock()
	h.splashes, h.samples = nil, nil
	h.mu.Unlock()
	h.wake()
}

// sample is a timer that only shows how it looks.
type sample struct {
	trigger.RunningTimer
	until time.Time
}

// sampleFor is how long a sample is shown at most.
const sampleFor = 10 * time.Second

// ShowTimer shows a timer that belongs to no engine for a few seconds. One
// with the same name takes its place.
func (h *HUD) ShowTimer(t trigger.RunningTimer) {
	until := time.Now().Add(sampleFor)
	if !t.End.IsZero() && t.End.Before(until) {
		until = t.End
	}
	h.mu.Lock()
	h.samples = slices.DeleteFunc(h.samples, func(s sample) bool { return s.Name == t.Name })
	h.samples = append(h.samples, sample{t, until})
	h.mu.Unlock()
	h.wake()
}

// Sample shows example timers and a splash, to see where they appear.
func (h *HUD) Sample() {
	now := time.Now()
	h.ShowTimer(trigger.RunningTimer{Name: "Example timer", Color: "#ef4444", Start: now, End: now.Add(8 * time.Second)})
	h.ShowTimer(trigger.RunningTimer{Name: "Another example", Start: now.Add(-5 * time.Second), End: now.Add(15 * time.Second)})
	h.splash(trigger.Splash{Text: "Example splash"}, now)
	h.wake()
}

// Monitors returns the screens found last, and why overlays do not work.
func (h *HUD) Monitors() ([]overlay.Monitor, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.monitors), h.err
}

// pane is one overlay window and what it shows.
type pane struct {
	name   string
	win    overlay.Window
	bounds image.Rectangle
	scale  float64
	shown  bool
	last   any // what the picture was made from
}

func (p *pane) close() {
	if p.win != nil {
		p.win.Close()
	}
	*p = pane{name: p.name}
}

func (p *pane) hide() {
	if p.shown {
		p.win.Hide()
		p.shown, p.last = false, nil
	}
}

// Run shows overlays until ctx is done.
func (h *HUD) Run(ctx context.Context) {
	bars, texts := &pane{name: "timers"}, &pane{name: "splash"}
	defer bars.close()
	defer texts.close()
	fonts := faces{}
	var looked time.Time
	next := time.NewTimer(0)
	defer next.Stop()
	for {
		now := time.Now()
		if now.Sub(looked) >= lookAgain {
			looked = now
			h.lookUp()
		}
		wait, err := h.show(bars, texts, fonts, now)
		if err != nil {
			// The display went away, for example: start over with new windows.
			bars.close()
			texts.close()
			h.setErr(err)
			wait = time.Second
		}
		next.Reset(max(0, min(wait, time.Until(looked.Add(lookAgain)))))
		select {
		case <-ctx.Done():
			return
		case <-h.poke:
		case <-next.C:
		}
	}
}

func (h *HUD) setErr(err error) {
	h.mu.Lock()
	h.err = err
	h.mu.Unlock()
}

func (h *HUD) lookUp() {
	all, err := h.look()
	if err == nil && len(all) == 0 {
		err = errors.New("no monitor found")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err = err; err != nil {
		all = nil
	}
	h.monitors = all
}

// show brings the windows up to date and returns when to do it again.
func (h *HUD) show(bars, texts *pane, fonts faces, now time.Time) (time.Duration, error) {
	timers := h.timers()
	h.mu.Lock()
	h.splashes = slices.DeleteFunc(h.splashes, func(s splash) bool { return !s.end.After(now) })
	h.samples = slices.DeleteFunc(h.samples, func(s sample) bool { return !s.until.After(now) })
	for i, s := range h.samples {
		timers = slices.Insert(timers, i, s.RunningTimer)
	}
	splashes, layout, monitors := slices.Clone(h.splashes), h.layout, h.monitors
	h.mu.Unlock()

	if len(monitors) == 0 {
		bars.close()
		texts.close()
		return lookAgain, nil
	}
	if !layout.Show {
		bars.hide()
		texts.hide()
		return lookAgain, nil
	}
	wait := lookAgain
	// Windows are opened ahead of the first alert, which then shows faster.
	if err := h.placePane(texts, layout.Splash, monitors); err != nil {
		return 0, err
	}
	if err := h.placePane(bars, layout.Timers, monitors); err != nil {
		return 0, err
	}
	if len(splashes) == 0 {
		texts.hide()
	} else {
		for _, s := range splashes {
			wait = min(wait, s.end.Sub(now))
		}
		if last, ok := texts.last.([]splash); !ok || !slices.Equal(last, splashes) {
			if err := h.put(texts, splashes, drawSplashes(fonts, texts.bounds.Size(), texts.scale, splashes)); err != nil {
				return 0, err
			}
		}
	}
	if len(timers) == 0 {
		bars.hide()
	} else {
		wait = min(wait, frame)
		look := newBarLook(bars.bounds.Size(), bars.scale)
		all := look.bars(timers, now)
		if last, ok := bars.last.([]bar); !ok || !slices.Equal(last, all) {
			if err := h.put(bars, all, look.draw(fonts, all)); err != nil {
				return 0, err
			}
		}
	}
	return wait, nil
}

func (h *HUD) placePane(p *pane, a Area, monitors []overlay.Monitor) error {
	r, scale := a.place(monitors)
	if p.win != nil && r == p.bounds && scale == p.scale {
		return nil
	}
	p.close()
	win, err := h.open(overlay.Options{Bounds: r})
	if err != nil {
		return err
	}
	p.win, p.bounds, p.scale = win, r, scale
	return nil
}

func (h *HUD) put(p *pane, from any, img *image.RGBA) error {
	if err := p.win.Draw(img); err != nil {
		return err
	}
	p.shown, p.last = true, from
	if h.drew != nil {
		h.drew(p.name, img)
	}
	return nil
}
