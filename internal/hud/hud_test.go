package hud

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/overlay"
	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

func TestPlace(t *testing.T) {
	two := []overlay.Monitor{
		{Name: "DP-1", Bounds: image.Rect(1920, 0, 1920+3840, 2160), Primary: true},
		{Name: "HDMI-1", Bounds: image.Rect(0, 200, 1920, 1280)},
	}
	a := Area{X: 0.25, Y: 0.5, W: 0.5, H: 0.25, Scale: 1.5}
	for _, c := range []struct {
		monitor string
		want    image.Rectangle
		scale   float64
	}{
		{"", image.Rect(2880, 1080, 4800, 1620), 3},
		{"HDMI-1", image.Rect(480, 740, 1440, 1010), 1.5},
		{"unplugged", image.Rect(2880, 1080, 4800, 1620), 3},
	} {
		a.Monitor = c.monitor
		if r, s := a.place(two); r != c.want || s != c.scale {
			t.Errorf("%q: %v ×%v, want %v ×%v", c.monitor, r, s, c.want, c.scale)
		}
	}
}

func TestValidate(t *testing.T) {
	l := DefaultLayout()
	if err := l.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, a := range []Area{{}, {X: 0.9, W: 0.2, H: 0.1, Scale: 1}, {W: 0.2, H: 0.1}, {X: -1, W: 0.2, H: 0.1, Scale: 1}, {W: 0.01, H: 0.1, Scale: 1}, {W: 0.2, H: 0.1, Scale: 9}} {
		l.Splash = a
		if l.Validate() == nil {
			t.Errorf("accepted %+v", a)
		}
	}
}

func TestClock(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Second: "0.0", 0: "0.0", 1234 * time.Millisecond: "1.2", 9960 * time.Millisecond: "10",
		10 * time.Second: "10", 10001 * time.Millisecond: "11", 60 * time.Second: "1:00", 61500 * time.Millisecond: "1:02", 3700 * time.Second: "1:01:40",
	} {
		if got := clock(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

func TestBars(t *testing.T) {
	now := time.Now()
	l := newBarLook(image.Pt(200, 84), 1) // three of 26 with gaps of 3
	timers := []trigger.RunningTimer{
		{Name: "half", Start: now.Add(-20 * time.Second), End: now.Add(20 * time.Second)},
		{Name: "watch", Kind: trigger.Stopwatch, Start: now.Add(-65 * time.Second)},
		{Name: "third", Start: now, End: now.Add(time.Minute)},
	}
	got := l.bars(timers, now)
	if len(got) != 3 || got[0].fill != 100 || got[0].right != "20" || got[1].right != "1:05" || got[1].fill != 200 {
		t.Errorf("bars %+v", got)
	}
	got = l.bars(append(timers, timers[0]), now)
	if len(got) != 3 || got[2].name != "+2 more" {
		t.Errorf("too many bars: %+v", got)
	}
}

// ink counts pixels per third of the picture's height.
func ink(img *image.RGBA) (out [3]int) {
	b := img.Bounds()
	for y := range b.Dy() {
		for x := range b.Dx() {
			if img.RGBAAt(x, y).A > 0 {
				out[min(2, y*3/b.Dy())]++
			}
		}
	}
	return out
}

func TestPictures(t *testing.T) {
	now := time.Now()
	f := faces{}
	size := image.Pt(346, 200)
	bars := newBarLook(size, 1).draw(f, newBarLook(size, 1).bars([]trigger.RunningTimer{
		{Name: "Enrage", Color: "#ef4444", Start: now.Add(-57 * time.Second), End: now.Add(3 * time.Second)},
		{Name: "Mez: a very long name of a goblin that does not fit", Color: "#a855f7", Start: now.Add(-10 * time.Second), End: now.Add(32 * time.Second)},
		{Name: "Respawn", Start: now.Add(-100 * time.Second), End: now.Add(400 * time.Second)},
	}, now))
	if n := ink(bars); n[0] == 0 || n[2] != 0 {
		t.Errorf("bars are not at the top: %v", n)
	}
	list := []splash{
		{Splash: trigger.Splash{Text: "ENRAGE – turn!", Color: "#ff3030", Size: 60}},
		{Splash: trigger.Splash{Text: "Complete heal incoming on a tank with a very long name that needs space"}},
	}
	texts := drawSplashes(f, image.Pt(1152, 270), 1, list)
	if n := ink(texts); n[0] == 0 {
		t.Errorf("no splash at the top: %v", n)
	}
	for x := range 4 {
		if texts.RGBAAt(x, 90).A != 0 || texts.RGBAAt(1151-x, 90).A != 0 {
			t.Error("the long splash is cut at the edge")
			break
		}
	}
	// No room for all: the newest stays.
	small := drawSplashes(f, image.Pt(1152, 60), 1, list)
	if c := parseColor("", defaultSplash); !hasColor(small, c) {
		t.Error("the newest splash is missing in a small area")
	}
	if dir := os.Getenv("EQLYTICS_PICTURES"); dir != "" {
		for name, img := range map[string]*image.RGBA{"bars": bars, "splash": texts} {
			bg := image.NewRGBA(img.Bounds())
			draw.Draw(bg, bg.Bounds(), image.NewUniform(color.RGBA{70, 90, 60, 255}), image.Point{}, draw.Src)
			draw.Draw(bg, bg.Bounds(), img, image.Point{}, draw.Over)
			w, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(w, bg)
			w.Close()
		}
	}
}

func hasColor(img *image.RGBA, c color.RGBA) bool {
	b := img.Bounds()
	for y := range b.Dy() {
		for x := range b.Dx() {
			if img.RGBAAt(x, y) == c {
				return true
			}
		}
	}
	return false
}

type fakeWindow struct {
	mu     sync.Mutex
	bounds image.Rectangle
	draws  int
	shown  bool
	closed bool
	fail   bool
}

func (w *fakeWindow) Draw(*image.RGBA) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fail {
		return errors.New("gone")
	}
	w.draws++
	w.shown = true
	return nil
}
func (w *fakeWindow) Hide()       { w.mu.Lock(); w.shown = false; w.mu.Unlock() }
func (w *fakeWindow) Clicks() int { return 0 }
func (w *fakeWindow) Close()      { w.mu.Lock(); w.shown, w.closed = false, true; w.mu.Unlock() }

type desk struct {
	mu      sync.Mutex
	windows []*fakeWindow
}

func (d *desk) open(o overlay.Options) (overlay.Window, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	w := &fakeWindow{bounds: o.Bounds}
	d.windows = append(d.windows, w)
	return w, nil
}

// visible returns the bounds of the windows on screen.
func (d *desk) visible() (out []image.Rectangle) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, w := range d.windows {
		w.mu.Lock()
		if w.shown {
			out = append(out, w.bounds)
		}
		w.mu.Unlock()
	}
	return out
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 600 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("waited in vain for " + what)
}

func TestRun(t *testing.T) {
	var mu sync.Mutex
	var timers []trigger.RunningTimer
	h := New(func() []trigger.RunningTimer { mu.Lock(); defer mu.Unlock(); return slices.Clone(timers) })
	d := &desk{}
	h.open = d.open
	h.look = func() ([]overlay.Monitor, error) {
		return []overlay.Monitor{{Name: "A", Bounds: image.Rect(0, 0, 1000, 1000)}, {Name: "B", Bounds: image.Rect(1000, 0, 2000, 1000)}}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	until(t, "the windows", func() bool { d.mu.Lock(); defer d.mu.Unlock(); return len(d.windows) == 2 })
	if v := d.visible(); len(v) != 0 {
		t.Fatalf("visible with nothing to show: %v", v)
	}

	h.Handle(trigger.Event{Splash: &trigger.Splash{Text: "hello", Seconds: 0.15}})
	until(t, "the splash", func() bool { return len(d.visible()) == 1 })
	until(t, "the end of the splash", func() bool { return len(d.visible()) == 0 })

	mu.Lock()
	timers = []trigger.RunningTimer{{Name: "x", Start: time.Now(), End: time.Now().Add(time.Hour)}}
	mu.Unlock()
	h.Handle(trigger.Event{Timer: &timers[0]})
	until(t, "the timer", func() bool { return len(d.visible()) == 1 })

	l := DefaultLayout()
	l.Timers.Monitor = "B"
	h.SetLayout(l)
	until(t, "the timer on the other monitor", func() bool { v := d.visible(); return len(v) == 1 && v[0].Min.X >= 1000 })

	d.mu.Lock()
	for _, w := range d.windows {
		w.mu.Lock()
		w.fail = true
		w.mu.Unlock()
	}
	d.mu.Unlock()
	h.Handle(trigger.Event{Splash: &trigger.Splash{Text: "again"}})
	until(t, "new windows after an error", func() bool { return len(d.visible()) == 2 })

	l.Show = false
	h.SetLayout(l)
	until(t, "nothing with overlays off", func() bool { return len(d.visible()) == 0 })
	cancel()
	<-done
	for _, w := range d.windows {
		if !w.closed {
			t.Error("a window stayed open")
		}
	}
}

// TestRealWindows measures from the event to the picture on this computer.
func TestRealWindows(t *testing.T) {
	if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" {
		t.Skip("no DISPLAY")
	}
	h := New(func() []trigger.RunningTimer { return nil })
	drawn := make(chan time.Time, 10)
	h.drew = func(string, *image.RGBA) { drawn <- time.Now() }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	time.Sleep(300 * time.Millisecond)
	if m, err := h.Monitors(); err != nil {
		t.Fatal(err)
	} else {
		t.Logf("monitors: %+v", m)
	}
	var took []time.Duration
	for i := range 20 {
		start := time.Now()
		h.Handle(trigger.Event{Splash: &trigger.Splash{Text: "Complete heal on " + string(rune('A'+i)), Seconds: 0.02}})
		select {
		case at := <-drawn:
			took = append(took, at.Sub(start))
		case <-time.After(5 * time.Second):
			t.Fatal("no picture")
		}
		time.Sleep(40 * time.Millisecond) // it is hidden again
	}
	slices.Sort(took)
	t.Logf("event to picture: median %v, worst %v", took[10], took[19])
	if took[10] > 50*time.Millisecond {
		t.Error("too slow")
	}
}
