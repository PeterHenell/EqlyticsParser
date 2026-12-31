package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/source"
	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

// triggerRunner runs the triggers of the character whose log is followed. It
// reads the log itself, next to the tailer, so that parsing and saving cannot
// delay a trigger.
type triggerRunner struct {
	store  *trigger.Store
	engine *trigger.Engine
	alerts *alerts

	mu        sync.Mutex
	err       string // the files cannot be read
	character string // trigger.CharacterKey
	recent    []trigger.Event
	changed   chan struct{} // the page changed the triggers

	// Used by runTriggers only.
	path   string // the log being read
	tailed string // the log the tailer last followed
	cancel context.CancelFunc
	done   chan struct{}
}

// maxRecent is how many events the status shows.
const maxRecent = 50

func newTriggerRunner(dir string) *triggerRunner {
	r := &triggerRunner{changed: make(chan struct{}, 1)}
	r.engine = trigger.NewEngine(func(ev trigger.Event) {
		r.alerts.handle(ev)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.recent = append(r.recent, ev)
		if n := len(r.recent) - maxRecent; n > 0 {
			r.recent = slices.Delete(r.recent, 0, n)
		}
	})
	var err error
	r.store, err = trigger.OpenStore(dir)
	r.setErr(err)
	r.alerts = newAlerts(dir, r.engine.Timers, r.store.SoundPath)
	return r
}

func (r *triggerRunner) setErr(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err = ""
	if err != nil {
		r.err = err.Error()
	}
}

// load gives the engine the triggers that are on for the current character.
func (r *triggerRunner) load() {
	name, srv, _ := source.CharacterServer(r.path)
	key := trigger.CharacterKey(name, srv)
	r.mu.Lock()
	r.character = key
	r.mu.Unlock()
	active := r.store.Active(key)
	r.engine.Load(active, name) // what cannot run is in State
	r.alerts.prepare(active, name)
}

// follow stops reading and, unless path is "", reads that log from pos on.
func (r *triggerRunner) follow(ctx context.Context, path string, pos source.Position, speed float64) {
	if r.cancel != nil {
		r.cancel()
		<-r.done
		r.cancel = nil
	}
	r.engine.Reset()
	r.alerts.hud.Clear()
	r.path = path
	r.load()
	if path == "" {
		return
	}
	r.engine.SetSpeed(speed)
	ctx, r.cancel = context.WithCancel(ctx)
	r.done = make(chan struct{})
	go func(done chan struct{}) {
		defer close(done)
		if err := r.engine.Run(ctx, path, pos); err != nil && ctx.Err() == nil {
			r.setErr(err)
		}
	}(r.done)
}

// runTriggers keeps the runner on the followed log until ctx is done.
func (s *Server) runTriggers(ctx context.Context) {
	r := s.triggers
	defer r.follow(ctx, "", source.Position{}, 1)
	var watch logWatch
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for n := 0; ; n++ {
		st := s.tailer.Status()
		path := st.LogPath
		if st.State == "idle" {
			path = "" // stopped; after an error in saving, triggers go on
		}
		if path != r.tailed {
			r.tailed = path
			if path != r.path {
				pos, speed := source.Position{}, 1.0
				if st.Replay != nil {
					speed = st.Replay.Speed // its log starts out empty
				} else if path != "" {
					pos, _ = source.EndPosition(path) // not there: wait for it
				}
				r.follow(ctx, path, pos, speed)
			}
		}
		if n%4 == 0 {
			if changed, err := r.store.Changed(); changed || err != nil {
				r.setErr(err)
				if changed {
					r.load()
				}
			}
			if cfg := s.Config(); path != "" && st.Replay == nil && st.CaughtUp && cfg.LogPath == path && !cfg.StayOnLog {
				if next, from := watch.check(path, time.Now()); next != "" {
					r.follow(ctx, next, source.Position{Offset: from}, 1)
					r.tailed = next
					s.switchLog(path, next)
				}
			} else {
				watch = logWatch{}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-r.changed:
			r.load()
		case <-tick.C:
		}
	}
}

// switchLog follows another character's log and remembers it.
func (s *Server) switchLog(from, to string) {
	s.mu.Lock()
	if s.cfg.LogPath != from {
		s.mu.Unlock()
		return // the player just picked one
	}
	s.cfg.LogPath = to
	cfg := s.cfg
	err := SaveConfig(s.ConfigPath, cfg)
	s.mu.Unlock()
	if err == nil {
		err = s.tailer.Start(cfg)
	}
	if err != nil {
		s.triggers.setErr(err)
	}
}

// logWatch notices that the player went on with another character: another
// log in the folder grows while the followed one has been quiet.
type logWatch struct {
	followed string
	sizes    map[string]int64
	grew     time.Time // when the followed log last grew
}

// quietBefore is how long the followed log must have been quiet. Leaving the
// game and coming back with another character takes longer, and with two
// games open at once the view does not jump between them.
const quietBefore = 10 * time.Second

// check returns the log to switch to, with its size before it grew, or "".
func (w *logWatch) check(followed string, now time.Time) (string, int64) {
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(followed), "eqlog_*.txt"))
	sizes := make(map[string]int64, len(files))
	next, from := "", int64(0)
	for _, f := range files {
		fi, err := os.Stat(f)
		if err != nil || fi.IsDir() {
			continue
		}
		sizes[f] = fi.Size()
		if w.followed != followed || fi.Size() <= w.sizes[f] {
			continue
		}
		if f == followed {
			w.grew = now
		} else {
			next, from = f, w.sizes[f]
		}
	}
	if w.followed != followed {
		w.grew = now
	}
	w.followed, w.sizes = followed, sizes
	if now.Sub(w.grew) < quietBefore {
		return "", 0
	}
	return next, from
}

// TriggerStatus is GET /api/triggers/status.
type TriggerStatus struct {
	Character string `json:"character"`
	// Running counts the triggers that are on; Problems are left out.
	Running  int                    `json:"running"`
	Problems []trigger.Problem      `json:"problems"`
	Error    string                 `json:"error,omitempty"`
	Timers   []trigger.RunningTimer `json:"timers"`
	Recent   []trigger.Event        `json:"recent"`
}

func (s *Server) triggerStatus(w http.ResponseWriter, _ *http.Request) {
	r := s.triggers
	st := TriggerStatus{Timers: r.engine.Timers()}
	st.Running, st.Problems = r.engine.State()
	r.mu.Lock()
	st.Character, st.Error, st.Recent = r.character, r.err, slices.Clone(r.recent)
	r.mu.Unlock()
	writeJSON(w, st)
}
