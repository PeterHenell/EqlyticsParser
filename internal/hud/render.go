package hud

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"golang.org/x/image/font"

	"github.com/PeterHenell/EqlyticsParser/internal/overlay"
	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

const (
	defaultBar    = "#3b82f6"
	defaultSplash = "#ffcc33"
	defaultSize   = 48
	defaultStay   = 4 * time.Second
	maxSplashes   = 5
)

// parseColor reads #rrggbb.
func parseColor(s, otherwise string) color.RGBA {
	if len(s) == 7 && s[0] == '#' {
		if v, err := strconv.ParseUint(s[1:], 16, 32); err == nil {
			return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
		}
	}
	return parseColor(otherwise, "#ffffff")
}

// faces keeps the fonts by size.
type faces map[int]font.Face

func (f faces) get(px float64) font.Face {
	n := max(6, int(math.Round(px)))
	if f[n] == nil {
		if len(f) > 50 { // many odd sizes from fitting splashes
			clear(f)
		}
		face, err := overlay.Face(float64(n))
		if err != nil {
			panic(err) // the font is built in
		}
		f[n] = face
	}
	return f[n]
}

// clock formats a time left: 1:05, 42, 9.3.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < 9950*time.Millisecond {
		return strconv.FormatFloat(d.Seconds(), 'f', 1, 64)
	}
	// Rounded up, so that a 60 s timer starts at 1:00.
	return whole(int((d + time.Second - time.Millisecond) / time.Second))
}

func whole(s int) string {
	switch {
	case s >= 3600:
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	case s >= 60:
		return fmt.Sprintf("%d:%02d", s/60, s%60)
	}
	return strconv.Itoa(s)
}

// bar is a timer the way it is drawn; two equal ones look the same.
type bar struct {
	name, right string
	color       string
	fill        int // pixels
	urgent      bool
}

// barLook holds the sizes of the timer bars.
type barLook struct {
	size               image.Point // of the window
	scale              float64
	height, gap, count int // count is how many fit
}

func newBarLook(size image.Point, scale float64) barLook {
	l := barLook{size: size, scale: scale}
	l.height = max(10, int(math.Round(26*scale)))
	l.gap = max(1, int(math.Round(3*scale)))
	l.count = max(1, (size.Y+l.gap)/(l.height+l.gap))
	return l
}

// bars lays out the timers. When they do not all fit, the last line counts
// the others.
func (l barLook) bars(timers []trigger.RunningTimer, now time.Time) []bar {
	more := 0
	if len(timers) > l.count {
		more = len(timers) - (l.count - 1)
		timers = timers[:l.count-1]
	}
	out := make([]bar, 0, len(timers)+1)
	for _, t := range timers {
		b := bar{name: t.Name, color: t.Color, fill: l.size.X}
		if t.End.IsZero() {
			b.right = whole(int(max(0, now.Sub(t.Start)) / time.Second))
		} else {
			left := t.End.Sub(now)
			b.right = clock(left)
			if total := t.End.Sub(t.Start); total > 0 {
				b.fill = int(math.Round(float64(l.size.X) * max(0, min(1, float64(left)/float64(total)))))
			}
			b.urgent = left < 5*time.Second
		}
		out = append(out, b)
	}
	if more > 0 {
		out = append(out, bar{name: fmt.Sprintf("+%d more", more), color: "#52525b"})
	}
	return out
}

func (l barLook) draw(f faces, bars []bar) *image.RGBA {
	img := image.NewRGBA(image.Rectangle{Max: l.size})
	face := f.get(float64(l.height) * 0.62)
	pad := max(3, l.height/4)
	for i, b := range bars {
		y := i * (l.height + l.gap)
		r := image.Rect(0, y, l.size.X, min(y+l.height, l.size.Y))
		overlay.Fill(img, r, color.RGBA{A: 150})
		c := parseColor(b.color, defaultBar)
		fill := r
		fill.Max.X = b.fill
		overlay.Fill(img, fill, color.NRGBA{c.R, c.G, c.B, 215})
		m := face.Metrics()
		base := y + (l.height+m.Ascent.Ceil()-m.Descent.Ceil())/2
		rightColor := color.RGBA{255, 255, 255, 255}
		if b.urgent {
			rightColor = color.RGBA{255, 230, 90, 255}
		}
		w := font.MeasureString(face, b.right).Ceil()
		overlay.Text(img, face, l.size.X-pad-w, base, b.right, rightColor)
		overlay.Text(img, face, pad, base, shorten(face, b.name, l.size.X-3*pad-w), color.RGBA{255, 255, 255, 255})
	}
	return img
}

// shorten cuts s with an ellipsis to fit width.
func shorten(face font.Face, s string, width int) string {
	if font.MeasureString(face, s).Ceil() <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		if t := string(r) + "…"; font.MeasureString(face, t).Ceil() <= width {
			return t
		}
	}
	return ""
}

// splash is a text on screen until end.
type splash struct {
	trigger.Splash
	end time.Time
}

// drawSplashes stacks the texts, the newest at the bottom, each centered. The
// oldest are left out when there is no room.
func drawSplashes(f faces, size image.Point, scale float64, list []splash) *image.RGBA {
	img := image.NewRGBA(image.Rectangle{Max: size})
	type line struct {
		text   string
		face   font.Face
		color  color.Color
		height int
	}
	const edge = 4
	var lines []line
	room := size.Y
	for i := len(list) - 1; i >= 0; i-- {
		s := list[i]
		px := float64(s.Size)
		if px <= 0 {
			px = defaultSize
		}
		px *= scale
		face := f.get(px)
		// A long text gets smaller, down to half, and is cut after that.
		if w := font.MeasureString(face, s.Text).Ceil(); w > size.X-2*edge {
			face = f.get(max(px/2, px*float64(size.X-2*edge)/float64(w)-1))
		}
		m := face.Metrics()
		h := m.Ascent.Ceil() + m.Descent.Ceil() + edge
		if h > room && len(lines) > 0 {
			break
		}
		room -= h
		lines = append(lines, line{shorten(face, s.Text, size.X-2*edge), face, parseColor(s.Color, defaultSplash), h})
	}
	y := 0
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		w := font.MeasureString(l.face, l.text).Ceil()
		overlay.Text(img, l.face, (size.X-w)/2, y+edge/2+l.face.Metrics().Ascent.Ceil(), l.text, l.color)
		y += l.height
	}
	return img
}
