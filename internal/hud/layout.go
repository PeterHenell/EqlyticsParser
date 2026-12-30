// Package hud draws what triggers show over the game: timer bars and splash
// texts, each in an area of a monitor that the player picks.
package hud

import (
	"errors"
	"image"
	"math"

	"github.com/PeterHenell/EqlyticsParser/internal/overlay"
)

// Area is a place on a monitor. X, Y, W and H are shares of the monitor, so
// that it stays in place when the resolution changes.
type Area struct {
	// Monitor is a name from overlay.Monitors; "" and a monitor that is not
	// connected mean the main one.
	Monitor string  `json:"monitor"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	W       float64 `json:"w"`
	H       float64 `json:"h"`
	// Scale makes everything larger or smaller. 1 fits a 1080p game; higher
	// resolutions are taken into account by themselves.
	Scale float64 `json:"scale"`
}

// Layout says what is shown where.
type Layout struct {
	Show   bool `json:"show"`
	Timers Area `json:"timers"`
	Splash Area `json:"splash"`
}

// DefaultLayout has the timers at the left and splashes above the middle.
func DefaultLayout() Layout {
	return Layout{
		Show:   true,
		Timers: Area{X: 0.02, Y: 0.25, W: 0.18, H: 0.4, Scale: 1},
		Splash: Area{X: 0.2, Y: 0.15, W: 0.6, H: 0.25, Scale: 1},
	}
}

// Validate checks both areas.
func (l *Layout) Validate() error { return errors.Join(l.Timers.validate(), l.Splash.validate()) }

func (a Area) validate() error {
	const slack = 1e-6
	for _, v := range []float64{a.X, a.Y, a.W, a.H} {
		if !(v >= 0 && v <= 1) {
			return errors.New("an overlay area must lie on its monitor")
		}
	}
	if a.W < 0.03 || a.H < 0.03 {
		return errors.New("an overlay area must be at least 3% of the monitor wide and high")
	}
	if a.X+a.W > 1+slack || a.Y+a.H > 1+slack {
		return errors.New("an overlay area must lie on its monitor")
	}
	if !(a.Scale >= 0.3 && a.Scale <= 4) {
		return errors.New("the overlay size must be between 30% and 400%")
	}
	return nil
}

// place returns the area in pixels, and how much larger than at 1080p
// everything is drawn there.
func (a Area) place(monitors []overlay.Monitor) (image.Rectangle, float64) {
	m := monitors[0].Bounds
	for _, o := range monitors {
		if o.Name == a.Monitor {
			m = o.Bounds
		}
	}
	w, h := float64(m.Dx()), float64(m.Dy())
	at := func(share, size float64) int { return int(math.Round(share * size)) }
	r := image.Rect(m.Min.X+at(a.X, w), m.Min.Y+at(a.Y, h), m.Min.X+at(a.X+a.W, w), m.Min.Y+at(a.Y+a.H, h))
	// The shorter side: a game on a portrait or an ultrawide monitor.
	return r, min(w, h) / 1080 * a.Scale
}
