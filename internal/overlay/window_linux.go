package overlay

import (
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/shape"
	"github.com/jezek/xgb/xproto"
)

// The library logs to stderr when there is no .Xauthority, which is normal.
func init() { xgb.Logger = log.New(io.Discard, "", 0) }

type x11Window struct {
	conn    *xgb.Conn
	win     xproto.Window
	gc      xproto.Gcontext
	size    image.Point
	managed bool
	clicks  atomic.Int64
	mu      sync.Mutex
	last    []byte // the picture shown, nil while hidden
	done    chan struct{}
	once    sync.Once
}

// Monitors lists the screens, the main one first.
func Monitors() ([]Monitor, error) {
	c, err := connect()
	if err != nil {
		return nil, err
	}
	defer c.Close()
	scr := xproto.Setup(c).DefaultScreen(c)
	if all := randrMonitors(c, scr.Root); len(all) > 0 {
		return all, nil
	}
	return []Monitor{{Name: "screen", Primary: true, Bounds: image.Rect(0, 0, int(scr.WidthInPixels), int(scr.HeightInPixels))}}, nil
}

func randrMonitors(c *xgb.Conn, root xproto.Window) []Monitor {
	if randr.Init(c) != nil {
		return nil
	}
	if v, err := randr.QueryVersion(c, 1, 5).Reply(); err != nil || v.MajorVersion == 1 && v.MinorVersion < 5 {
		return nil
	}
	r, err := randr.GetMonitors(c, root, true).Reply()
	if err != nil {
		return nil
	}
	var all []Monitor
	for _, m := range r.Monitors {
		if m.Width == 0 || m.Height == 0 {
			continue
		}
		out := Monitor{Primary: m.Primary, Bounds: image.Rect(int(m.X), int(m.Y), int(m.X)+int(m.Width), int(m.Y)+int(m.Height))}
		if a, err := xproto.GetAtomName(c, m.Name).Reply(); err == nil {
			out.Name = a.Name
		}
		all = append(all, out)
	}
	return mainFirst(all)
}

func connect() (*xgb.Conn, error) {
	c, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("cannot reach the X server (on Wayland, XWayland must be running): %w", err)
	}
	return c, nil
}

// New opens an overlay window.
func New(opt Options) (Window, error) {
	c, err := connect()
	if err != nil {
		return nil, err
	}
	w, err := newX11(c, opt)
	if err != nil {
		c.Close()
		return nil, err
	}
	return w, nil
}

func newX11(c *xgb.Conn, opt Options) (*x11Window, error) {
	if err := shape.Init(c); err != nil {
		return nil, fmt.Errorf("X server without the shape extension: %w", err)
	}
	scr := xproto.Setup(c).DefaultScreen(c)
	visual, ok := argbVisual(scr)
	if !ok {
		return nil, errors.New("X server without a transparent (32-bit) visual")
	}
	cmap, err := xproto.NewColormapId(c)
	if err != nil {
		return nil, err
	}
	if err := xproto.CreateColormapChecked(c, xproto.ColormapAllocNone, cmap, scr.Root, visual).Check(); err != nil {
		return nil, err
	}
	win, err := xproto.NewWindowId(c)
	if err != nil {
		return nil, err
	}
	b, bypass := opt.Bounds, uint32(1)
	if opt.Managed {
		bypass = 0
	}
	// Values follow the bit order of the mask.
	err = xproto.CreateWindowChecked(c, 32, win, scr.Root, int16(b.Min.X), int16(b.Min.Y), uint16(b.Dx()), uint16(b.Dy()), 0,
		xproto.WindowClassInputOutput, visual,
		xproto.CwBackPixel|xproto.CwBorderPixel|xproto.CwOverrideRedirect|xproto.CwEventMask|xproto.CwColormap,
		[]uint32{0, 0, bypass, xproto.EventMaskExposure | xproto.EventMaskButtonPress, uint32(cmap)}).Check()
	if err != nil {
		return nil, err
	}
	// An empty input area: the mouse goes to whatever is below.
	if err := shape.RectanglesChecked(c, shape.SoSet, shape.SkInput, xproto.ClipOrderingUnsorted, win, 0, 0, nil).Check(); err != nil {
		return nil, err
	}
	if opt.Managed {
		if err := setManagedHints(c, win, b); err != nil {
			return nil, err
		}
	}
	gc, err := xproto.NewGcontextId(c)
	if err != nil {
		return nil, err
	}
	if err := xproto.CreateGCChecked(c, gc, xproto.Drawable(win), 0, nil).Check(); err != nil {
		return nil, err
	}
	w := &x11Window{conn: c, win: win, gc: gc, size: b.Size(), managed: opt.Managed, done: make(chan struct{})}
	go w.events()
	go w.keepOnTop()
	return w, nil
}

func argbVisual(scr *xproto.ScreenInfo) (xproto.Visualid, bool) {
	for _, d := range scr.AllowedDepths {
		if d.Depth != 32 {
			continue
		}
		for _, v := range d.Visuals {
			if v.Class == xproto.VisualClassTrueColor && v.RedMask == 0xff0000 && v.BlueMask == 0xff {
				return v.VisualId, true
			}
		}
	}
	return 0, false
}

// setManagedHints tells the window manager: above other windows, no frame,
// no taskbar entry, no focus, at this position.
func setManagedHints(c *xgb.Conn, win xproto.Window, b image.Rectangle) error {
	atom := func(name string) (xproto.Atom, error) {
		r, err := xproto.InternAtom(c, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0, err
		}
		return r.Atom, nil
	}
	set := func(prop, typ string, values ...uint32) error {
		p, err := atom(prop)
		if err != nil {
			return err
		}
		t, err := atom(typ)
		if err != nil {
			return err
		}
		buf := make([]byte, 4*len(values))
		for i, v := range values {
			xgb.Put32(buf[4*i:], v)
		}
		return xproto.ChangePropertyChecked(c, xproto.PropModeReplace, win, p, t, 32, uint32(len(values)), buf).Check()
	}
	var states []uint32
	for _, n := range []string{"_NET_WM_STATE_ABOVE", "_NET_WM_STATE_STAYS_ON_TOP", "_NET_WM_STATE_SKIP_TASKBAR", "_NET_WM_STATE_SKIP_PAGER"} {
		a, err := atom(n)
		if err != nil {
			return err
		}
		states = append(states, uint32(a))
	}
	kind, err := atom("_NET_WM_WINDOW_TYPE_NOTIFICATION")
	if err != nil {
		return err
	}
	hints := make([]uint32, 18)
	hints[0], hints[1], hints[2] = 1|4, uint32(b.Min.X), uint32(b.Min.Y) // USPosition | PPosition
	return errors.Join(
		set("_NET_WM_STATE", "ATOM", states...),
		set("_NET_WM_WINDOW_TYPE", "ATOM", uint32(kind)),
		set("_MOTIF_WM_HINTS", "_MOTIF_WM_HINTS", 2, 0, 0, 0, 0),
		set("WM_HINTS", "WM_HINTS", 1, 0, 0, 0, 0, 0, 0, 0, 0), // input: no
		set("WM_NORMAL_HINTS", "WM_SIZE_HINTS", hints...),
	)
}

func (w *x11Window) events() {
	for {
		ev, err := w.conn.WaitForEvent()
		if ev == nil && err == nil {
			return // closed
		}
		switch ev.(type) {
		case xproto.ButtonPressEvent:
			w.clicks.Add(1)
		case xproto.ExposeEvent:
			w.mu.Lock()
			if w.last != nil {
				_ = w.put(w.last)
			}
			w.mu.Unlock()
		}
	}
}

// keepOnTop raises the window again now and then: a game that is started or
// switched to later may put itself above it.
func (w *x11Window) keepOnTop() {
	if w.managed {
		return // the window manager does it
	}
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-w.done:
			return
		case <-t.C:
			w.mu.Lock()
			hidden := w.last == nil
			w.mu.Unlock()
			if hidden {
				continue
			}
			xproto.ConfigureWindow(w.conn, w.win, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
		}
	}
}

func (w *x11Window) Draw(img *image.RGBA) error {
	if img.Bounds().Size() != w.size {
		return errors.New("overlay: picture and window differ in size")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	hidden := w.last == nil
	pix := bgra(img)
	if hidden {
		// On top of what was opened in the meantime.
		xproto.ConfigureWindow(w.conn, w.win, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
		if err := xproto.MapWindowChecked(w.conn, w.win).Check(); err != nil {
			return err
		}
	}
	w.last = pix
	return w.put(pix)
}

func (w *x11Window) Hide() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.last != nil {
		w.last = nil
		xproto.UnmapWindow(w.conn, w.win)
	}
}

// put sends the picture in strips that fit in one X request.
func (w *x11Window) put(pix []byte) error {
	row := w.size.X * 4
	rows := 200_000 / row
	if rows < 1 {
		return errors.New("overlay: window too wide")
	}
	for y := 0; y < w.size.Y; y += rows {
		n := min(rows, w.size.Y-y)
		err := xproto.PutImageChecked(w.conn, xproto.ImageFormatZPixmap, xproto.Drawable(w.win), w.gc,
			uint16(w.size.X), uint16(n), 0, int16(y), 0, 32, pix[y*row:(y+n)*row]).Check()
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *x11Window) Clicks() int { return int(w.clicks.Load()) }

func (w *x11Window) Close() {
	w.once.Do(func() {
		close(w.done)
		w.conn.Close()
	})
}
