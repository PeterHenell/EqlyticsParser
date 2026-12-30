// Package pipeline wires reader -> parser -> enricher -> sink.
//
// Stages are goroutines joined by bounded channels of line batches. Parsing
// runs in its own goroutine; enrichment is single-threaded and ordered
// because it is stateful. A full 1.2M-line log parses in a few seconds, so
// no parallel parse stage is needed yet.
package pipeline

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
	"github.com/PeterHenell/EqlyticsParser/internal/parser"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// Config for one run over one log file.
type Config struct {
	Path   string
	From   source.Position
	Follow bool
	// Next and Wait are passed to source.Read (following an archived log).
	Next   string
	Wait   bool
	Poll   time.Duration
	Enrich enrich.Config // LogID is filled in by Run
	// Progress, when set, is called after each processed batch with the
	// position to resume from and the current log id.
	Progress func(pos source.Position, logID string) error
	// Idle, when set, is called while following each time the reader has
	// caught up (after quiet fights were closed).
	Idle func() error
	// NoPrescan skips the player-learning pass over the existing file.
	NoPrescan bool
	// PrescanPath, when set, is scanned for players instead of Path (a
	// replay knows the whole original log up front).
	PrescanPath string
	// PrescanAlso is scanned too: the archive the log continues, since a
	// log that was just started names few players.
	PrescanAlso string
	// Now returns the current floating local time (tests override it).
	Now func() time.Time
	// Parser reads the lines (default parser.Live).
	Parser *parser.Parser
}

// Stats counts what a run saw.
type Stats struct {
	Lines     int64
	Malformed int64
	ByType    map[model.EventType]int64
	Resets    int
}

type parsed struct {
	line source.Line
	ev   model.Event
	err  error
}

// Run processes the log until EOF or until ctx is done, which is not an error.
// Open fights are closed at the end.
func Run(ctx context.Context, cfg Config, sink enrich.Sink) (*Enrichment, error) {
	if cfg.Now == nil {
		cfg.Now = FloatingNow
	}
	if cfg.Parser == nil {
		cfg.Parser = parser.Live
	}
	logID, err := source.LogID(cfg.Path)
	missing := cfg.Wait && errors.Is(err, os.ErrNotExist)
	if missing {
		logID, err = source.LogIDFor(cfg.Path, ""), nil
	}
	if err != nil {
		return nil, err
	}
	ecfg := cfg.Enrich
	ecfg.LogID = logID
	if !cfg.NoPrescan {
		scan := cfg.Path
		if cfg.PrescanPath != "" {
			scan = cfg.PrescanPath
		}
		var scans []string
		if cfg.PrescanAlso != "" {
			scans = append(scans, cfg.PrescanAlso)
		}
		if !missing || scan != cfg.Path {
			scans = append(scans, scan)
		}
		for _, p := range scans {
			if ecfg.Roster, err = Prescan(ctx, cfg.Parser, p, ecfg.Character, ecfg.Roster); err != nil {
				return nil, err
			}
		}
	}
	ecfg.CritAfterHit = cfg.Parser.CritAfterHit
	en := enrich.New(ecfg, sink)
	res := &Enrichment{Enricher: en, Stats: Stats{ByType: map[model.EventType]int64{}}}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	lines := make(chan []source.Line, 16)
	events := make(chan []parsed, 16)
	readErr := make(chan error, 1)
	go func() {
		defer close(lines)
		readErr <- source.Read(ctx, cfg.Path, cfg.From, source.Options{Follow: cfg.Follow, Poll: cfg.Poll, IdleMarkers: cfg.Follow, Next: cfg.Next, Wait: cfg.Wait}, lines)
	}()
	go func() {
		defer close(events)
		for batch := range lines {
			out := make([]parsed, len(batch))
			for i, l := range batch {
				out[i].line = l
				ts, body, err := logline.Split(l.Text)
				if err != nil {
					out[i].err = err
					continue
				}
				out[i].ev = cfg.Parser.Parse(ts, body)
			}
			select {
			case events <- out:
			case <-ctx.Done():
				return
			}
		}
	}()

	var procErr error
	for batch := range events {
		if procErr != nil {
			continue // drain
		}
		if len(batch) == 0 {
			procErr = en.Idle(cfg.Now())
			if procErr == nil && cfg.Idle != nil {
				procErr = cfg.Idle()
			}
			if procErr != nil {
				cancel()
			}
			continue
		}
		for i := range batch {
			p := &batch[i]
			// The id depends on the first line, which may be new: the file
			// was replaced, or it was still empty when the run started.
			id := logID
			if p.line.No == 1 {
				id = source.LogIDFor(cfg.Path, p.line.Text)
			}
			if p.line.Reset {
				res.Resets++
			}
			if p.line.Reset || id != logID {
				logID = id
				if procErr = en.Reset(logID); procErr != nil {
					break
				}
			}
			res.Lines++
			if p.err != nil {
				res.Malformed++
				continue
			}
			p.ev.LineNo = p.line.No
			res.ByType[p.ev.Type]++
			if procErr = en.Process(&p.ev); procErr != nil {
				break
			}
		}
		if procErr == nil && cfg.Progress != nil {
			procErr = en.Flush()
		}
		if procErr == nil && cfg.Progress != nil {
			last := batch[len(batch)-1].line
			procErr = cfg.Progress(source.Position{Offset: last.End, LineNo: last.No}, logID)
		}
		if procErr != nil {
			cancel()
		}
	}
	err = <-readErr
	if procErr != nil {
		return res, procErr
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		return res, err
	}
	return res, en.Close()
}

// Enrichment is the result of a run.
type Enrichment struct {
	*enrich.Enricher
	Stats
}

// FloatingNow is the current local wall-clock time expressed in UTC, the
// same convention as log timestamps (see logline).
func FloatingNow() time.Time {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), n.Hour(), n.Minute(), n.Second(), 0, time.UTC)
}

// Prescan reads the file as it is now and returns the players it can
// identify (see enrich.Learner), including the given roster.
func Prescan(ctx context.Context, p *parser.Parser, path, self string, roster []enrich.Player) ([]enrich.Player, error) {
	l := enrich.NewLearner(self, roster)
	lines := make(chan []source.Line, 16)
	errc := make(chan error, 1)
	go func() {
		defer close(lines)
		errc <- source.Read(ctx, path, source.Position{}, source.Options{}, lines)
	}()
	for batch := range lines {
		for _, ln := range batch {
			ts, body, err := logline.Split(ln.Text)
			if err != nil || !enrich.Wants(body) {
				continue
			}
			ev := p.Parse(ts, body)
			l.Observe(&ev)
		}
	}
	if err := <-errc; err != nil {
		return nil, err
	}
	return l.Players(), nil
}
