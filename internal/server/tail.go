package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/live"
	"github.com/PeterHenell/EqlyticsParser/internal/replay"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// Status is shown in the UI header.
type Status struct {
	State       string    `json:"state"` // idle, starting, tailing, error
	Error       string    `json:"error,omitempty"`
	LogPath     string    `json:"log_path,omitempty"`
	Character   string    `json:"character,omitempty"`
	Server      string    `json:"server,omitempty"`
	DataDir     string    `json:"data_dir,omitempty"`
	StartedAt   time.Time `json:"started_at,omitempty"`
	LineNo      int64     `json:"line_no"`
	LinesPerSec float64   `json:"lines_per_sec"`
	CaughtUp    bool      `json:"caught_up"`
	// Reparse is set when this run deleted the log's stored data and reads
	// it again from line 1.
	Reparse bool `json:"reparse,omitempty"`
	// Replay is set while an old log is replayed instead of tailed.
	Replay *ReplayStatus `json:"replay,omitempty"`
}

// ReplayStatus describes a running replay.
type ReplayStatus struct {
	Source string    `json:"source"`
	Speed  float64   `json:"speed"`
	Done   bool      `json:"done"`
	Clock  time.Time `json:"clock"` // replay log time
}

// Tailer runs at most one followed log at a time.
type Tailer struct {
	mu     sync.Mutex
	status Status
	agg    *live.Aggregator
	cancel context.CancelFunc
	done   chan struct{}

	rateAt   time.Time
	rateLine int64
	// Now overrides the clock that closes quiet fights (tests).
	Now func() time.Time

	ctx         context.Context
	replayClock *replay.Clock
	replayDir   string
	replayDone  chan struct{}
}

// NewTailer starts idle.
func NewTailer() *Tailer {
	return &Tailer{status: Status{State: "idle"}, agg: live.NewAggregator()}
}

// Status returns a copy of the current status.
func (t *Tailer) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.statusLocked()
}

// statusLocked copies the status, including the replay part.
func (t *Tailer) statusLocked() Status {
	st := t.status
	if st.Replay != nil {
		r := *st.Replay
		if t.replayClock != nil {
			r.Clock = t.replayClock.Now()
		}
		st.Replay = &r
	}
	return st
}

// Aggregator returns the current session's aggregator.
func (t *Tailer) Aggregator() *live.Aggregator {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.agg
}

// Start stops any running tail and follows cfg.LogPath with a fresh
// aggregator. Lines already in the file are read first (resuming from the
// data folder's manifest when there is one), then new lines as they come.
func (t *Tailer) Start(cfg Config) error {
	return t.start(cfg, t.Now, nil, "", false)
}

// Reparse stops any running tail, deletes everything the data folder holds
// for cfg.LogPath (its Parquet parts and manifest entry, like "parse
// -fresh"), then follows the log again from line 1. Other logs' data is
// left alone.
func (t *Tailer) Reparse(cfg Config) error {
	if cfg.DataDir == "" {
		return errors.New("no data folder configured, so there is nothing to reparse")
	}
	return t.start(cfg, t.Now, nil, "", true)
}

// StartReplay replays src into a temporary log at speed times real time and
// follows that log, as if the game were writing it now. Nothing is written
// to the data folder.
func (t *Tailer) StartReplay(cfg Config, src string, speed float64) error {
	if speed <= 0 || speed > 1000 {
		return errors.New("replay speed must be between 0 and 1000")
	}
	first, err := replay.FirstTime(src)
	if err != nil {
		return err
	}
	t.Stop()
	dir, err := os.MkdirTemp("", "eqlytics-replay-")
	if err != nil {
		return err
	}
	dst := filepath.Join(dir, filepath.Base(src))
	if err := os.WriteFile(dst, nil, 0o644); err != nil {
		os.RemoveAll(dir)
		return err
	}
	clock := replay.NewClock(first.Add(-time.Second), speed)
	cfg.LogPath, cfg.DataDir = dst, ""
	rs := &ReplayStatus{Source: src, Speed: speed}
	if err := t.start(cfg, clock.Now, rs, src, false); err != nil {
		os.RemoveAll(dir)
		return err
	}
	t.mu.Lock()
	t.replayClock, t.replayDir = clock, dir
	ctx, done := t.ctx, t.replayDone
	t.mu.Unlock()
	go func() {
		defer close(done)
		err := replay.Run(ctx, src, dst, clock)
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.status.Replay == rs {
			rs.Done = true
			if err != nil && !errors.Is(err, context.Canceled) {
				t.status.State, t.status.Error = "error", err.Error()
			}
		}
	}()
	return nil
}

func (t *Tailer) start(cfg Config, now func() time.Time, rs *ReplayStatus, prescan string, fresh bool) error {
	if cfg.LogPath == "" {
		return errors.New("no log file configured")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	t.Stop()
	opt := ingest.Options{
		Path: cfg.LogPath, Data: cfg.DataDir, Follow: true,
		Gap: time.Duration(cfg.CombatGapS) * time.Second, RosterPath: cfg.RosterPath, Now: now,
		Parser:      cfg.Parser,
		PrescanPath: prescan,
		Fresh:       fresh,
	}
	_, from, err := ingest.Prepare(&opt)
	if err != nil {
		return err
	}
	agg := live.NewAggregator()
	if rs != nil {
		agg.SetClock(now)
	}
	opt.Sinks = []enrich.Sink{agg}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	opt.Progress = func(pos source.Position, _ string) error {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.status.LineNo = pos.LineNo
		t.status.State = "tailing"
		return nil
	}
	opt.Idle = func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.status.State, t.status.CaughtUp = "tailing", true
	}

	t.mu.Lock()
	t.agg, t.cancel, t.done, t.ctx = agg, cancel, done, ctx
	t.replayDone = nil
	if rs != nil {
		t.replayDone = make(chan struct{})
	}
	t.rateAt, t.rateLine = time.Now(), from.LineNo
	t.status = Status{State: "starting", LogPath: cfg.LogPath, Character: opt.Character, Server: opt.Server,
		DataDir: cfg.DataDir, StartedAt: time.Now(), LineNo: from.LineNo, Replay: rs, Reparse: fresh}
	t.mu.Unlock()

	go func() {
		defer close(done)
		_, err := ingest.Run(ctx, opt)
		t.mu.Lock()
		defer t.mu.Unlock()
		if err != nil && !errors.Is(err, context.Canceled) {
			t.status.State, t.status.Error = "error", err.Error()
			return
		}
		t.status.State = "idle"
	}()
	return nil
}

// Stop ends the running tail (flushing the data folder) and waits for it.
func (t *Tailer) Stop() {
	t.mu.Lock()
	cancel, done, rdone, rdir := t.cancel, t.done, t.replayDone, t.replayDir
	t.cancel, t.done, t.replayDone, t.replayDir, t.replayClock = nil, nil, nil, "", nil
	t.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
	if rdone != nil {
		<-rdone
	}
	if rdir != "" {
		os.RemoveAll(rdir)
	}
}

// tick updates the line rate; the hub calls it once per snapshot.
func (t *Tailer) tick() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if dt := now.Sub(t.rateAt); dt >= time.Second {
		t.status.LinesPerSec = float64(t.status.LineNo-t.rateLine) / dt.Seconds()
		t.rateAt, t.rateLine = now, t.status.LineNo
	}
	return t.statusLocked()
}
