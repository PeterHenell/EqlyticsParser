// Package overlay draws small see-through windows on top of a game: always
// on top, never focused, and transparent to the mouse.
//
// Windows uses a layered window. Linux uses an X11 window, which also works
// on Wayland desktops through XWayland (where Wine games run as well).
package overlay

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Options for a new window.
type Options struct {
	Bounds image.Rectangle // position and size in screen pixels
	// Managed asks the Linux window manager to keep the window on top,
	// instead of bypassing the window manager. Ignored on Windows.
	Managed bool
}

// Monitor is a screen in the desktop's pixel space.
type Monitor struct {
	Name    string // stable while the same screen stays on the same connector
	Bounds  image.Rectangle
	Primary bool
}

// Window is one overlay window. It stays invisible until the first Draw. Its
// methods may be called from any goroutine.
type Window interface {
	// Draw shows img (premultiplied alpha, the size of the window). It
	// returns when the system has accepted the picture.
	Draw(img *image.RGBA) error
	// Hide takes the window off the screen, so that it costs the game
	// nothing, until the next Draw.
	Hide()
	// Clicks counts mouse clicks that reached the window. It stays 0 when
	// clicks pass through to the game.
	Clicks() int
	Close()
}

// Screen returns the main monitor's area in pixels.
func Screen() (image.Rectangle, error) {
	all, err := Monitors()
	if err != nil {
		return image.Rectangle{}, err
	}
	return all[0].Bounds, nil
}

var parseFont = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(gobold.TTF) })

// Face returns the overlay font at a pixel size.
func Face(px float64) (font.Face, error) {
	f, err := parseFont()
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
}

// Text draws s with its baseline at x, y and a dark outline, so it stays
// readable on any background.
func Text(dst draw.Image, face font.Face, x, y int, s string, c color.Color) {
	d := font.Drawer{Dst: dst, Face: face, Src: image.NewUniform(color.RGBA{A: 230})}
	for _, o := range [][2]int{{-2, 0}, {2, 0}, {0, -2}, {0, 2}, {-1, -1}, {1, 1}, {-1, 1}, {1, -1}} {
		d.Dot = fixed.P(x+o[0], y+o[1])
		d.DrawString(s)
	}
	d.Src, d.Dot = image.NewUniform(c), fixed.P(x, y)
	d.DrawString(s)
}

// mainFirst puts the primary monitor at the start and keeps the order of the
// others.
func mainFirst(all []Monitor) []Monitor {
	slices.SortStableFunc(all, func(a, b Monitor) int {
		switch {
		case a.Primary == b.Primary:
			return 0
		case a.Primary:
			return -1
		}
		return 1
	})
	return all
}

// Fill paints r with c over what is there.
func Fill(dst draw.Image, r image.Rectangle, c color.Color) {
	draw.Draw(dst, r, image.NewUniform(c), image.Point{}, draw.Over)
}

// bgra converts to the byte order both systems want.
func bgra(img *image.RGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		src, dst := img.Pix[y*img.Stride:y*img.Stride+w*4], out[y*w*4:]
		for i := 0; i < len(src); i += 4 {
			dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], src[i+3]
		}
	}
	return out
}
