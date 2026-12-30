package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/live"
	"github.com/PeterHenell/EqlyticsParser/internal/replay"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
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
	// Archive is the archived log being read before the log itself.
	Archive string `json:"archive,omitempty"`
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
	op     sync.Mutex // held while starting, stopping or archiving
	mu     sync.Mutex
	status Status
	agg    *live.Aggregator
	cancel context.CancelFunc
	done   chan struct{}

	// pending is an archive still being followed because the game had it
	// open when it was moved; "" once the game writes a new log.
	pending string

	rateAt   time.Time
	rateLine int64
	// Now overrides the clock that closes quiet fights (tests).
	Now func() time.Time
	// QuietWait is how long Archive waits at most for a moment in which the
	// game writes nothing.
	QuietWait time.Duration

	ctx         context.Context
	replayClock *replay.Clock
	replayDir   string
	replayDone  chan struct{}
}

// NewTailer starts idle.
func NewTailer() *Tailer {
	return &Tailer{QuietWait: 10 * time.Second, status: Status{State: "idle"}, agg: live.NewAggregator()}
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
// Archives of the log that are not fully stored are read before it.
func (t *Tailer) Start(cfg Config) error {
	t.op.Lock()
	defer t.op.Unlock()
	return t.start(cfg, t.Now, startOptions{})
}

// Reparse stops any running tail, deletes everything the data folder holds
// for cfg.LogPath and its archives (their Parquet parts and manifest entry, like "parse
// -fresh"), then reads the archives and follows the log again from line 1.
// Data from an archive that no longer exists, and other logs' data, is left
// alone.
func (t *Tailer) Reparse(cfg Config) error {
	if cfg.DataDir == "" {
		return errors.New("no data folder configured, so there is nothing to reparse")
	}
	t.op.Lock()
	defer t.op.Unlock()
	return t.start(cfg, t.Now, startOptions{fresh: true})
}

// errNotNow means archiving would cut a fight in two or lose the place.
var errNotNow = errors.New("archiving waits until the fight is over and the log has been read; try again in a moment")

// Archive moves cfg.LogPath into its archive folder and returns where it
// went. Following then restarts where it was, keeping the live session: first
// whatever is left to read in the moved file, then the new log.
func (t *Tailer) Archive(cfg Config) (string, error) {
	t.op.Lock()
	defer t.op.Unlock()
	check := func() (agg *live.Aggregator, following bool, err error) {
		t.mu.Lock()
		defer t.mu.Unlock()
		st := t.statusLocked()
		following = st.Replay == nil && st.LogPath == cfg.LogPath && (st.State == "starting" || st.State == "tailing")
		if following && (!st.CaughtUp || t.agg.InFight()) {
			return nil, true, errNotNow
		}
		return t.agg, following, nil
	}
	if _, _, err := check(); err != nil {
		return "", err
	}
	waitQuiet(cfg.LogPath, t.QuietWait)
	agg, following, err := check() // a fight may have begun
	if err != nil {
		return "", err
	}
	// Move first, while it is quiet: stopping can take seconds. The running
	// tail has the file open and does not mind.
	moved, err := source.MoveToArchive(cfg.LogPath, time.Now())
	if err != nil || !following {
		return moved, err
	}
	t.stop()
	return moved, t.start(cfg, t.Now, startOptions{agg: agg})
}

// waitQuiet returns when the log has not grown for a second, or after max.
// Windows refuses the game its log for the instant it is being renamed, and
// the game may then drop the line.
func waitQuiet(path string, max time.Duration) {
	const quiet, step = time.Second, 50 * time.Millisecond
	size := int64(-1)
	var since time.Time
	for start := time.Now(); time.Since(start) < max; time.Sleep(step) {
		fi, err := os.Stat(path)
		if err != nil {
			return
		}
		if fi.Size() != size {
			size, since = fi.Size(), time.Now()
		} else if time.Since(since) >= quiet {
			return
		}
	}
}

// Compress compresses an archive. It returns errNotNow when a run that is
// catching up may still read it, and does nothing while the game has it open. Starting and stopping wait meanwhile, so
// the file cannot disappear from under a run that is about to open it.
// cfg is the followed log's.
func (t *Tailer) Compress(cfg Config, path string) error {
	t.op.Lock()
	defer t.op.Unlock()
	t.mu.Lock()
	st, pending, agg := t.statusLocked(), t.pending, t.agg
	t.mu.Unlock()
	running := st.State == "starting" || st.State == "tailing"
	if running && (st.Replay != nil || !st.CaughtUp) {
		return errNotNow
	}
	if path == pending {
		if st.LogPath != cfg.LogPath || agg.InFight() || source.HasWriter(path) {
			return nil
		}
		// The game closed the archive and has written nothing since: stop
		// following it and wait for the new log. A later call compresses.
		t.stop()
		return t.start(cfg, t.Now, startOptions{agg: agg})
	}
	_, err := source.CompressArchive(path)
	if errors.Is(err, source.ErrInUse) {
		return nil
	}
	return err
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
	t.op.Lock()
	defer t.op.Unlock()
	t.stop()
	dir, err := os.MkdirTemp("", "eqlytics-replay-")
	if err != nil {
		return err
	}
	dst := filepath.Join(dir, source.OriginalName(src))
	if err := os.WriteFile(dst, nil, 0o644); err != nil {
		os.RemoveAll(dir)
		return err
	}
	clock := replay.NewClock(first.Add(-time.Second), speed)
	cfg.LogPath, cfg.DataDir = dst, ""
	rs := &ReplayStatus{Source: src, Speed: speed}
	if err := t.start(cfg, clock.Now, startOptions{replay: rs, prescan: src}); err != nil {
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

type startOptions struct {
	replay  *ReplayStatus
	prescan string           // scanned for players instead of the log
	fresh   bool             // delete what is stored and read from line 1
	agg     *live.Aggregator // carry on this live session
}

// archivesToRead plans the reading of a log's archives: those not fully
// stored, oldest first (all of them when fresh). follow is the newest one
// when the game still has it open and has not started a new log.
func archivesToRead(cfg Config, fresh bool) (read []string, follow, newest string, err error) {
	arcs, err := source.Archives(cfg.LogPath)
	if err != nil || len(arcs) == 0 {
		return nil, "", "", err
	}
	last := arcs[len(arcs)-1]
	if _, serr := os.Stat(cfg.LogPath); errors.Is(serr, os.ErrNotExist) && !last.Compressed && source.HasWriter(last.Path) {
		follow, arcs = last.Path, arcs[:len(arcs)-1]
	}
	if cfg.DataDir == "" {
		return nil, follow, last.Path, nil
	}
	for _, a := range arcs {
		if !fresh {
			id, err := source.LogID(a.Path)
			if err != nil {
				return nil, "", "", err
			}
			if pos, ok, err := parquet.Resume(cfg.DataDir, id); err != nil {
				return nil, "", "", err
			} else if ok && pos.Offset >= a.Size {
				continue
			}
		}
		read = append(read, a.Path)
	}
	return read, follow, last.Path, nil
}

func (t *Tailer) start(cfg Config, now func() time.Time, so startOptions) error {
	rs, fresh := so.replay, so.fresh
	if cfg.LogPath == "" {
		return errors.New("no log file configured")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	t.stop()
	var archives []string
	var pending, newest string
	if rs == nil {
		var err error
		if archives, pending, newest, err = archivesToRead(cfg, fresh); err != nil {
			return err
		}
	}
	opt := ingest.Options{
		Path: cfg.LogPath, Data: cfg.DataDir, Follow: true,
		Gap: time.Duration(cfg.CombatGapS) * time.Second, RosterPath: cfg.RosterPath, Now: now,
		Parser:      cfg.Parser,
		PrescanPath: so.prescan,
		Fresh:       fresh,
		Wait:        newest != "",
		PrescanAlso: newest,
	}
	if pending != "" {
		opt.Path, opt.Next, opt.PrescanAlso = pending, cfg.LogPath, ""
	}
	logID, from, err := ingest.Prepare(&opt)
	if err != nil {
		return err
	}
	agg := so.agg
	if agg == nil {
		agg = live.NewAggregator()
	}
	if rs != nil {
		agg.SetClock(now)
	}
	opt.Sinks = []enrich.Sink{agg}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	opt.Progress = func(pos source.Position, id string) error {
		t.mu.Lock()
		defer t.mu.Unlock()
		if id != logID {
			t.pending = "" // the game started a new log
		}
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
	t.replayDone, t.pending = nil, pending
	if rs != nil {
		t.replayDone = make(chan struct{})
	}
	t.rateAt, t.rateLine = time.Now(), from.LineNo
	t.status = Status{State: "starting", LogPath: cfg.LogPath, Character: opt.Character, Server: opt.Server,
		DataDir: cfg.DataDir, StartedAt: time.Now(), LineNo: from.LineNo, Replay: rs, Reparse: fresh}
	t.mu.Unlock()

	go func() {
		defer close(done)
		err := t.readArchives(ctx, opt, archives)
		if err == nil && ctx.Err() == nil {
			_, err = ingest.Run(ctx, opt)
		}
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

// readArchives stores the given archives the way opt stores the log.
func (t *Tailer) readArchives(ctx context.Context, opt ingest.Options, archives []string) error {
	defer func() {
		t.mu.Lock()
		t.status.Archive = ""
		t.mu.Unlock()
	}()
	for _, p := range archives {
		if ctx.Err() != nil {
			return nil
		}
		t.mu.Lock()
		t.status.Archive = filepath.Base(p)
		t.mu.Unlock()
		o := opt
		o.Path, o.Next, o.PrescanAlso, o.Follow, o.Wait, o.Idle = p, "", "", false, false, nil
		o.Progress = func(pos source.Position, _ string) error {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.status.LineNo, t.status.State = pos.LineNo, "tailing"
			return nil
		}
		if _, err := ingest.Run(ctx, o); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
	}
	return nil
}

// Stop ends the running tail (flushing the data folder) and waits for it.
func (t *Tailer) Stop() {
	t.op.Lock()
	defer t.op.Unlock()
	t.stop()
}

func (t *Tailer) stop() {
	t.mu.Lock()
	cancel, done, rdone, rdir := t.cancel, t.done, t.replayDone, t.replayDir
	t.cancel, t.done, t.replayDone, t.replayDir, t.replayClock, t.pending = nil, nil, nil, "", nil, ""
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
