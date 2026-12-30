package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/hud"
	"github.com/PeterHenell/EqlyticsParser/internal/overlay"
	"github.com/PeterHenell/EqlyticsParser/internal/sound"
	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

// AlertSettings is overlays.json next to the settings file: where and how
// this player sees and hears triggers. It is not part of shared triggers.
type AlertSettings struct {
	Format int `json:"format"`
	hud.Layout
	Volume int  `json:"volume"` // percent
	Mute   bool `json:"mute"`
	// Voice is a name from sound.SpeechStatus; "" is the system's choice.
	Voice string `json:"voice"`
}

const (
	alertsFile   = "overlays.json"
	alertsFormat = 1
)

func defaultAlerts() AlertSettings {
	return AlertSettings{Format: alertsFormat, Layout: hud.DefaultLayout(), Volume: 70}
}

func (a *AlertSettings) validate() error {
	if a.Format != alertsFormat {
		return fmt.Errorf("%s was written by a newer Eqlytics (format %d)", alertsFile, a.Format)
	}
	if a.Volume < 0 || a.Volume > 100 {
		return errors.New("the volume must be between 0 and 100")
	}
	return a.Layout.Validate()
}

// alerts shows and plays what triggers ask for.
type alerts struct {
	path      string
	hud       *hud.HUD
	player    *sound.Player
	soundPath func(file string) string

	mu   sync.Mutex
	set  AlertSettings
	err  error // the file cannot be read
	mod  time.Time
	size int64
}

func newAlerts(dir string, timers func() []trigger.RunningTimer, soundPath func(string) string) *alerts {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	a := &alerts{
		path: filepath.Join(dir, alertsFile), hud: hud.New(timers), soundPath: soundPath,
		player: sound.NewPlayer(filepath.Join(filepath.Dir(DefaultDataDir()), "eqlytics-voice"), filepath.Join(cache, "eqlytics", "speech")),
		set:    defaultAlerts(),
	}
	a.reload()
	a.apply()
	return a
}

// reload reads the file when it has changed since, and reports whether it did.
func (a *alerts) reload() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	fi, err := os.Stat(a.path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			a.err = err
		}
		return false
	}
	if fi.ModTime().Equal(a.mod) && fi.Size() == a.size {
		return false
	}
	a.mod, a.size = fi.ModTime(), fi.Size()
	set := defaultAlerts() // for what an older file lacks
	b, err := os.ReadFile(a.path)
	if err == nil {
		err = json.Unmarshal(b, &set)
	}
	if err == nil {
		err = set.validate()
	}
	if err != nil {
		a.err = fmt.Errorf("%s: %w", a.path, err)
		return false
	}
	a.set, a.err = set, nil
	return true
}

func (a *alerts) settings() AlertSettings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.set
}

func (a *alerts) apply() {
	set := a.settings()
	a.hud.SetLayout(set.Layout)
	a.player.Set(set.Volume, set.Mute, set.Voice)
}

// save changes the settings and writes the file.
func (a *alerts) save(change func(*AlertSettings)) error {
	a.mu.Lock()
	set := a.set
	change(&set)
	set.Format = alertsFormat
	err := set.validate()
	if err == nil {
		err = writeFileJSON(a.path, set)
	}
	if err == nil {
		a.set, a.err = set, nil
		if fi, serr := os.Stat(a.path); serr == nil {
			a.mod, a.size = fi.ModTime(), fi.Size()
		}
	}
	a.mu.Unlock()
	if err == nil {
		a.apply()
	}
	return err
}

// handle takes an event from the engine and returns at once.
func (a *alerts) handle(ev trigger.Event) {
	a.hud.Handle(ev)
	switch {
	case ev.Sound != nil && ev.Sound.File != "":
		a.player.Play("", a.soundPath(ev.Sound.File), ev.Sound.Volume)
	case ev.Sound != nil:
		a.player.Play(ev.Sound.Name, "", ev.Sound.Volume)
	case ev.Speech != nil:
		a.player.Say(ev.Speech.Text, ev.Speech.Interrupt)
	}
}

// prepare readies sounds and phrases of the triggers that are on.
func (a *alerts) prepare(triggers []*trigger.Trigger, character string) {
	phrases, files := trigger.Prepare(triggers, character)
	for i, f := range files {
		files[i] = a.soundPath(f)
	}
	a.player.Forget()
	a.player.Prepare(phrases)
	go func() {
		for _, f := range files {
			a.player.Preload(f)
		}
	}()
}

// run shows overlays until ctx is done.
func (a *alerts) run(ctx context.Context) {
	done := make(chan struct{})
	go func() { defer close(done); a.hud.Run(ctx) }()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-tick.C:
			if a.reload() {
				a.apply()
			}
		}
	}
	<-done
	a.player.Close()
}

// Muted reports whether sounds and speech are off.
func (s *Server) Muted() bool { return s.triggers.alerts.settings().Mute }

// SetMuted turns sounds and speech off or on.
func (s *Server) SetMuted(mute bool) error {
	return s.triggers.alerts.save(func(a *AlertSettings) { a.Mute = mute })
}

// AlertStatus is GET /api/overlays.
type AlertStatus struct {
	Settings AlertSettings      `json:"settings"`
	Monitors []AlertMonitor     `json:"monitors"`
	Sounds   []string           `json:"sounds"` // the built-in ones
	Speech   sound.SpeechStatus `json:"speech"`
	// Error is about the settings file, the others about the last attempt.
	Error        string `json:"error,omitempty"`
	OverlayError string `json:"overlay_error,omitempty"`
	SoundError   string `json:"sound_error,omitempty"`
	SpeechError  string `json:"speech_error,omitempty"`
}

// AlertMonitor is a screen an overlay can go to.
type AlertMonitor struct {
	Name    string `json:"name"`
	Primary bool   `json:"primary"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
}

func message(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (a *alerts) status() AlertStatus {
	a.mu.Lock()
	st := AlertStatus{Settings: a.set, Error: message(a.err)}
	a.mu.Unlock()
	st.Sounds, st.Speech = trigger.Sounds, a.player.Speech()
	var monitors []overlay.Monitor
	monitors, err := a.hud.Monitors()
	st.OverlayError, st.SoundError, st.SpeechError = message(err), message(a.player.Err()), message(a.player.SpeechErr())
	st.Monitors = make([]AlertMonitor, len(monitors))
	for i, m := range monitors {
		st.Monitors[i] = AlertMonitor{m.Name, m.Primary || i == 0, m.Bounds.Min.X, m.Bounds.Min.Y, m.Bounds.Dx(), m.Bounds.Dy()}
	}
	return st
}

func (s *Server) getAlerts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.triggers.alerts.status())
}

func (s *Server) putAlerts(w http.ResponseWriter, r *http.Request) {
	var set AlertSettings
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&set); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	set.Format = alertsFormat
	if err := set.validate(); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	a := s.triggers.alerts
	if err := a.save(func(old *AlertSettings) { *old = set }); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	if s.OnMuted != nil {
		s.OnMuted(set.Mute)
	}
	writeJSON(w, a.status())
}

// testAlerts shows or plays an example: {"what": "overlays"}, {"what":
// "sound", "name": "bell"} or {"what": "speech", "text": "..."}.
func (s *Server) testAlerts(w http.ResponseWriter, r *http.Request) {
	var req struct{ What, Name, Text string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&req); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	a := s.triggers.alerts
	switch req.What {
	case "overlays":
		a.hud.Sample()
	case "sound":
		a.player.Play(req.Name, "", 0)
	case "speech":
		a.player.Say(req.Text, true)
	default:
		httpError(w, http.StatusBadRequest, errors.New("unknown test"))
		return
	}
	writeJSON(w, a.status())
}

func (s *Server) downloadVoice(w http.ResponseWriter, _ *http.Request) {
	a := s.triggers.alerts
	if err := a.player.DownloadVoice(); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, a.status())
}
