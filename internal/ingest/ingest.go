// Package ingest runs one log through the pipeline into the Parquet store
// and any extra sinks. It is shared by "eqlytics parse" and the server.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/parser"
	"github.com/PeterHenell/EqlyticsParser/internal/pipeline"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
	store "github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// Options for one run.
type Options struct {
	Path string // log file
	Data string // Parquet data folder; "" = do not store

	Follow  bool // keep reading as the game writes
	FromEnd bool // start at the current end (when there is nothing to resume)
	Fresh   bool // with Data: re-import from line 1
	// From, when non-nil, overrides where to start (e.g. a -state file).
	From *source.Position

	Character, Server string // default: from the file name
	// Parser is a parser id ("live", "ratquest-emu"); "" or "auto" picks
	// one by the server in the file name.
	Parser     string
	Gap        time.Duration
	RosterPath string

	Sinks []enrich.Sink // receive every record, after the store

	// Progress is called after each batch (after the store saw it).
	Progress func(pos source.Position, logID string) error
	// Idle is called while following whenever the reader has caught up.
	Idle func()
	// Log receives one-line notes (resume position, files written).
	Log io.Writer
	// PrescanPath is scanned for players instead of Path (replays).
	PrescanPath string
	// Next, Wait and PrescanAlso: see pipeline.Config.
	Next        string
	Wait        bool
	PrescanAlso string
	// Now overrides the clock used to close quiet fights (tests).
	Now func() time.Time
}

// Result of a run.
type Result struct {
	*pipeline.Enrichment
	Character, Server string
	LogID             string
	From              source.Position
	Files             int
	Compacted         store.CompactStats
}

// Prepare fills in character, server and the start position the way Run
// will, without reading the log body. Useful for status displays.
func Prepare(opt *Options) (logID string, from source.Position, err error) {
	if c, s, ok := source.CharacterServer(opt.Path); ok {
		if opt.Character == "" {
			opt.Character = c
		}
		if opt.Server == "" {
			opt.Server = s
		}
	}
	if opt.Gap <= 0 {
		opt.Gap = 15 * time.Second
	}
	logID, err = source.LogID(opt.Path)
	if opt.Wait && errors.Is(err, os.ErrNotExist) {
		return source.LogIDFor(opt.Path, ""), from, nil
	}
	if err != nil {
		return "", from, err
	}
	switch {
	case opt.From != nil:
		from = *opt.From
	case opt.Data != "" && !opt.Fresh:
		if p, ok, err := store.Resume(opt.Data, logID); err != nil {
			return "", from, err
		} else if ok {
			from = p
		}
	}
	if opt.FromEnd && from == (source.Position{}) {
		if from, err = source.EndPosition(opt.Path); err != nil {
			return "", from, err
		}
	}
	return logID, from, nil
}

// Run processes the log until EOF, or until ctx is done when following.
// With a data folder it stores everything, then writes players and compacts.
func Run(ctx context.Context, opt Options) (*Result, error) {
	logf := func(format string, a ...any) {
		if opt.Log != nil {
			fmt.Fprintf(opt.Log, format+"\n", a...)
		}
	}
	logID, from, err := Prepare(&opt)
	if err != nil {
		return nil, err
	}
	if from.LineNo > 0 {
		logf("starting at line %d", from.LineNo)
	}
	p, err := parser.Lookup(opt.Parser, opt.Server)
	if err != nil {
		return nil, err
	}
	logf("parser: %s", p.Name)
	ecfg := enrich.Config{CombatGap: opt.Gap, Character: opt.Character, Server: opt.Server}
	if opt.RosterPath != "" {
		f, err := os.Open(opt.RosterPath)
		if err != nil {
			return nil, err
		}
		ecfg.Roster, err = enrich.ReadRoster(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("roster: %w", err)
		}
	}

	abs, _ := filepath.Abs(opt.Path)
	var sinks enrich.Tee
	var pw *store.Writer
	if opt.Data != "" {
		pw, err = store.NewWriter(opt.Data, logID, abs, ecfg.Character, ecfg.Server, from == (source.Position{}), store.Options{})
		if err != nil {
			return nil, err
		}
		sinks = append(sinks, pw)
	}
	sinks = append(sinks, opt.Sinks...)
	lastCompact := time.Now()

	en, err := pipeline.Run(ctx, pipeline.Config{
		Path: opt.Path, From: from, Follow: opt.Follow, Enrich: ecfg, Now: opt.Now,
		PrescanPath: opt.PrescanPath, PrescanAlso: opt.PrescanAlso, Next: opt.Next, Wait: opt.Wait, Parser: p,
		Progress: func(pos source.Position, id string) error {
			if pw != nil {
				if err := pw.Progress(pos, id); err != nil {
					return err
				}
			}
			if opt.Progress != nil {
				return opt.Progress(pos, id)
			}
			return nil
		},
		Idle: func() error {
			if opt.Idle != nil {
				opt.Idle()
			}
			if pw == nil {
				return nil
			}
			// Caught up: write a finished encounter now so the Analytics
			// view can show its breakdown as soon as the fight is over.
			if err := pw.FlushEnded(); err != nil {
				return err
			}
			if time.Since(lastCompact) > time.Hour {
				lastCompact = time.Now()
				_, err := store.Compact(opt.Data)
				return err
			}
			return nil
		},
	}, sinks)
	res := &Result{Enrichment: en, Character: ecfg.Character, Server: ecfg.Server, LogID: logID, From: from}
	if pw != nil {
		if cerr := pw.Close(); err == nil {
			err = cerr
		}
		res.Files = pw.Files
		if err == nil && en != nil {
			err = store.WritePlayers(opt.Data, ecfg.Character, ecfg.Server, en.Players())
		}
		if err == nil {
			res.Compacted, err = store.Compact(opt.Data)
			logf("wrote %d files to %s, compacted %d files into %d", pw.Files, opt.Data, res.Compacted.FilesIn, res.Compacted.FilesOut)
		}
	}
	return res, err
}
