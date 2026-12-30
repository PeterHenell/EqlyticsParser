package overlay

import (
	"image"
	"testing"

	"github.com/jezek/xgb/xproto"
)

// checkPlacement warps no pointer: it asks the X server what is on screen.
func checkPlacement(t *testing.T, w Window, r image.Rectangle) {
	t.Helper()
	x := w.(*x11Window)
	a, err := xproto.GetWindowAttributes(x.conn, x.win).Reply()
	if err != nil {
		t.Fatal(err)
	}
	if a.MapState != xproto.MapStateViewable || !a.OverrideRedirect {
		t.Errorf("window attributes %+v", a)
	}
	img, err := xproto.GetImage(x.conn, xproto.ImageFormatZPixmap, xproto.Drawable(x.win), int16(r.Dx()/2), int16(r.Dy()/2), 1, 1, ^uint32(0)).Reply()
	if err != nil {
		t.Fatal(err)
	}
	if string(img.Data[:4]) != "\x00\x00\xff\xff" {
		t.Errorf("pixel % x, want opaque red", img.Data[:4])
	}
}

func checkHidden(t *testing.T, w Window) {
	t.Helper()
	x := w.(*x11Window)
	if a, err := xproto.GetWindowAttributes(x.conn, x.win).Reply(); err != nil || a.MapState != xproto.MapStateUnmapped {
		t.Errorf("hidden window: %+v, %v", a, err)
	}
}
