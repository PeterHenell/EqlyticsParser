package server

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/live"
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
}

// NewTailer starts idle.
func NewTailer() *Tailer {
	return &Tailer{status: Status{State: "idle"}, agg: live.NewAggregator()}
}

// Status returns a copy of the current status.
func (t *Tailer) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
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
	if cfg.LogPath == "" {
		return errors.New("no log file configured")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	t.Stop()
	opt := ingest.Options{
		Path: cfg.LogPath, Data: cfg.DataDir, Follow: true,
		Gap: time.Duration(cfg.CombatGapS) * time.Second, RosterPath: cfg.RosterPath, Now: t.Now,
	}
	_, from, err := ingest.Prepare(&opt)
	if err != nil {
		return err
	}
	agg := live.NewAggregator()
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
	t.agg, t.cancel, t.done = agg, cancel, done
	t.rateAt, t.rateLine = time.Now(), from.LineNo
	t.status = Status{State: "starting", LogPath: cfg.LogPath, Character: opt.Character, Server: opt.Server,
		DataDir: cfg.DataDir, StartedAt: time.Now(), LineNo: from.LineNo}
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
	cancel, done := t.cancel, t.done
	t.cancel, t.done = nil, nil
	t.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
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
	return t.status
}
