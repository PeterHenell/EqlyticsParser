package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
	"github.com/PeterHenell/EqlyticsParser/internal/pipeline"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
	store "github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// teeSink forwards to several sinks in order.
type teeSink []enrich.Sink

func (t teeSink) Event(ev *model.Event) error {
	for _, s := range t {
		if err := s.Event(ev); err != nil {
			return err
		}
	}
	return nil
}

func (t teeSink) CombatStart(c *enrich.Combat) error {
	for _, s := range t {
		if err := s.CombatStart(c); err != nil {
			return err
		}
	}
	return nil
}

func (t teeSink) CombatEnd(c *enrich.Combat) error {
	for _, s := range t {
		if err := s.CombatEnd(c); err != nil {
			return err
		}
	}
	return nil
}

func (t teeSink) EncounterEnd(e *enrich.Encounter) error {
	for _, s := range t {
		if err := s.EncounterEnd(e); err != nil {
			return err
		}
	}
	return nil
}

// parseCmd implements "eqlytics parse".
func parseCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("parse", flag.ContinueOnError)
	fs.SetOutput(stderr)
	follow := fs.Bool("follow", false, "keep reading new lines as the game writes them (Ctrl-C to stop)")
	fromEnd := fs.Bool("from-end", false, "with -follow: start at the current end of the file")
	statePath := fs.String("state", "", "resume file: start where the last run stopped and save the position while running")
	rosterPath := fs.String("roster", "", "guild or raid dump (/outputfile) to mark players")
	character := fs.String("character", "", "log owner (default: from the file name eqlog_<Character>_<server>.txt)")
	server := fs.String("server", "", "server (default: from the file name)")
	gap := fs.Duration("gap", 15*time.Second, "a fight ends after this long without damage to or from its enemy")
	only := fs.String("only", "", "what to print: all, events, combats (combat ends and encounters), players, none\n(default all, or none with -out)")
	out := fs.String("out", "", "data folder: write Parquet files there, resume where the last run stopped (see -fresh)")
	fresh := fs.Bool("fresh", false, "with -out: re-import the log from line 1, replacing its earlier files")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: eqlytics parse [flags] <log>\n\nPrints NDJSON records (each has \"record\": event, combat_start, combat_end, encounter or player)\nand/or writes Parquet files with -out.\n\nflags:")
		fs.PrintDefaults()
	}
	// Allow flags after the path too.
	var path string
	for {
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		if path != "" {
			return fmt.Errorf("parse: one log file expected, got %q and %q", path, fs.Arg(0))
		}
		path, args = fs.Arg(0), fs.Args()[1:]
	}
	if path == "" {
		fs.Usage()
		return errors.New("parse: missing log file")
	}
	if *only == "" {
		*only = "all"
		if *out != "" {
			*only = "none"
		}
	}
	switch *only {
	case "all", "events", "combats", "players", "none":
	default:
		return fmt.Errorf("parse: -only must be all, events, combats, players or none")
	}

	ecfg := enrich.Config{CombatGap: *gap, Character: *character, Server: *server}
	if c, s, ok := source.CharacterServer(path); ok {
		if ecfg.Character == "" {
			ecfg.Character = c
		}
		if ecfg.Server == "" {
			ecfg.Server = s
		}
	}
	if *rosterPath != "" {
		f, err := os.Open(*rosterPath)
		if err != nil {
			return err
		}
		ecfg.Roster, err = enrich.ReadRoster(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("roster: %w", err)
		}
	}

	abs, _ := filepath.Abs(path)
	var from source.Position
	if *statePath != "" {
		if st, err := loadState(*statePath); err == nil && st.Path == abs {
			if id, err := source.LogID(path); err == nil && id == st.LogID {
				from = st.Position
				fmt.Fprintf(stderr, "resuming at line %d\n", from.LineNo)
			}
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("state: %w", err)
		}
	}
	logID, err := source.LogID(path)
	if err != nil {
		return err
	}
	if *out != "" && !*fresh && from == (source.Position{}) {
		p, ok, err := store.Resume(*out, logID)
		if err != nil {
			return err
		}
		if ok {
			from = p
			fmt.Fprintf(stderr, "resuming at line %d (use -fresh to re-import)\n", from.LineNo)
		}
	}
	if *fromEnd && from == (source.Position{}) {
		p, err := source.EndPosition(path)
		if err != nil {
			return err
		}
		from = p
	}

	w := bufio.NewWriterSize(stdout, 256*1024)
	sink := &jsonSink{enc: json.NewEncoder(w), only: *only}
	sink.enc.SetEscapeHTML(false)
	var sinks teeSink
	if *only != "none" {
		sinks = append(sinks, sink)
	}
	var pw *store.Writer
	if *out != "" {
		pw, err = store.NewWriter(*out, logID, abs, ecfg.Character, ecfg.Server, from == (source.Position{}), store.Options{})
		if err != nil {
			return err
		}
		sinks = append(sinks, pw)
	}
	lastCompact := time.Now()

	ctx := context.Background()
	if *follow {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
	}

	var saver *stateSaver
	if *statePath != "" {
		saver = &stateSaver{path: *statePath, logPath: abs}
	}
	res, err := pipeline.Run(ctx, pipeline.Config{
		Path: path, From: from, Follow: *follow, Enrich: ecfg,
		Progress: func(pos source.Position, logID string) error {
			if *follow {
				w.Flush()
			}
			if saver != nil {
				saver.update(pos, logID, false)
			}
			if pw != nil {
				return pw.Progress(pos, logID)
			}
			return nil
		},
		Idle: func() error {
			if pw == nil {
				return nil
			}
			if err := pw.Tick(); err != nil {
				return err
			}
			if time.Since(lastCompact) > time.Hour {
				lastCompact = time.Now()
				_, err := store.Compact(*out)
				return err
			}
			return nil
		},
	}, sinks)
	if saver != nil {
		saver.flush()
	}
	if pw != nil {
		if cerr := pw.Close(); err == nil {
			err = cerr
		}
		if err == nil && res != nil {
			err = store.WritePlayers(*out, ecfg.Character, ecfg.Server, res.Players())
		}
		if err == nil {
			var st store.CompactStats
			st, err = store.Compact(*out)
			fmt.Fprintf(stderr, "wrote %d files to %s, compacted %d files into %d\n", pw.Files, *out, st.FilesIn, st.FilesOut)
		}
	}
	if res != nil && (*only == "players" || *only == "all") {
		for _, p := range res.Players() {
			if perr := sink.Player(p); err == nil {
				err = perr
			}
		}
	}
	if ferr := w.Flush(); err == nil {
		err = ferr
	}
	if res != nil {
		fmt.Fprintf(stderr, "lines %d, malformed %d, resets %d\n", res.Lines, res.Malformed, res.Resets)
		var types []string
		for t := range res.ByType {
			types = append(types, string(t))
		}
		sort.Strings(types)
		for _, t := range types {
			fmt.Fprintf(stderr, "  %-14s %d\n", t, res.ByType[model.EventType(t)])
		}
	}
	return err
}

type jsonSink struct {
	enc  *json.Encoder
	only string
}

func (s *jsonSink) Player(p enrich.Player) error {
	return s.enc.Encode(struct {
		Record string `json:"record"`
		enrich.Player
	}{"player", p})
}

func (s *jsonSink) Event(ev *model.Event) error {
	if s.only != "all" && s.only != "events" {
		return nil
	}
	return s.enc.Encode(struct {
		Record string `json:"record"`
		*model.Event
		Raw string `json:"raw"`
	}{"event", ev, ev.Raw})
}

func (s *jsonSink) CombatStart(c *enrich.Combat) error {
	if s.only != "all" {
		return nil
	}
	return s.enc.Encode(struct {
		Record      string    `json:"record"`
		LogID       string    `json:"log_id"`
		CombatID    int64     `json:"combat_id"`
		EncounterID int64     `json:"encounter_id"`
		Enemy       string    `json:"enemy"`
		Start       time.Time `json:"start_ts"`
	}{"combat_start", c.LogID, c.CombatID, c.EncounterID, c.Enemy, c.Start})
}

func (s *jsonSink) CombatEnd(c *enrich.Combat) error {
	if s.only != "all" && s.only != "combats" {
		return nil
	}
	return s.enc.Encode(struct {
		Record string `json:"record"`
		*enrich.Combat
	}{"combat_end", c})
}

func (s *jsonSink) EncounterEnd(e *enrich.Encounter) error {
	if s.only != "all" && s.only != "combats" {
		return nil
	}
	return s.enc.Encode(struct {
		Record string `json:"record"`
		*enrich.Encounter
	}{"encounter", e})
}

// state is the resume file.
type state struct {
	Path     string          `json:"path"`
	LogID    string          `json:"log_id"`
	Position source.Position `json:"position"`
	SavedAt  time.Time       `json:"saved_at"`
}

func loadState(path string) (state, error) {
	var st state
	b, err := os.ReadFile(path)
	if err != nil {
		return st, err
	}
	return st, json.Unmarshal(b, &st)
}

// stateSaver writes the resume file at most every 2 s, atomically.
type stateSaver struct {
	mu      sync.Mutex
	path    string
	logPath string
	cur     state
	dirty   bool
	last    time.Time
}

func (s *stateSaver) update(pos source.Position, logID string, force bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cur = state{Path: s.logPath, LogID: logID, Position: pos}
	s.dirty = true
	if force || time.Since(s.last) > 2*time.Second {
		s.save()
	}
}

func (s *stateSaver) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dirty {
		s.save()
	}
}

func (s *stateSaver) save() {
	s.cur.SavedAt = time.Now().UTC()
	b, _ := json.MarshalIndent(s.cur, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		if os.Rename(tmp, s.path) == nil {
			s.dirty, s.last = false, time.Now()
		}
	}
}
