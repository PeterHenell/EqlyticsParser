// Package parquet writes enriched events, fights, encounters and players as
// Hive-partitioned Parquet files that DuckDB (or any Parquet reader) can query:
//
//	<data>/events/character=X/server=Y/date=YYYY-MM-DD/part-<log>-<first>-<last>.parquet
//	<data>/unparsed/...   (same layout)
//	<data>/combats/...    (date = fight start)
//	<data>/encounters/...
//	<data>/players/character=X/server=Y/players.parquet
//	<data>/_manifest.json (per log: path and resume position)
package parquet

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	pq "github.com/parquet-go/parquet-go"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// Options control flushing.
type Options struct {
	// A flush writes every buffered row to new files and then records the
	// resume position. It happens when MaxRows rows are buffered or the
	// oldest buffered row is MaxAge old (whichever first), and at Close.
	MaxRows int           // default 50,000
	MaxAge  time.Duration // default 30 s
}

// Writer is an enrich.Sink that buffers rows and flushes them to Parquet.
// Flushes only happen at batch boundaries (Progress, Tick, Close), so the
// recorded resume position always matches what is on disk.
type Writer struct {
	data              string
	logID, logPath    string
	character, server string
	opt               Options

	events     map[string][]EventRow // by partKey(date, log id)
	unparsed   map[string][]UnparsedRow
	combats    map[string][]CombatRow
	encounters map[string][]EncounterRow
	buffered   int
	oldest     time.Time // wall clock of the first buffered row

	pos      source.Position
	manifest *Manifest
	finished []finished // logs replaced by the current one since the last flush
	Files    int        // files written so far
}

// NewWriter prepares a writer for one log. When fresh is true (parsing the
// log from line 1), files already written for this log id are removed first,
// so re-importing a log never duplicates rows.
func NewWriter(data, logID, logPath, character, server string, fresh bool, opt Options) (*Writer, error) {
	if opt.MaxRows <= 0 {
		opt.MaxRows = 50_000
	}
	if opt.MaxAge <= 0 {
		opt.MaxAge = 30 * time.Second
	}
	m, err := LoadManifest(data)
	if err != nil {
		return nil, err
	}
	w := &Writer{data: data, logID: logID, logPath: logPath, character: character, server: server, opt: opt,
		manifest: m}
	w.reset()
	if fresh {
		if err := w.purge(logID); err != nil {
			return nil, err
		}
	}
	return w, nil
}

func (w *Writer) reset() {
	w.events = map[string][]EventRow{}
	w.unparsed = map[string][]UnparsedRow{}
	w.combats = map[string][]CombatRow{}
	w.encounters = map[string][]EncounterRow{}
	w.buffered = 0
}

// purge deletes a log's files from every dataset and its manifest entry.
// The entry goes first: a run that stops halfway must not leave a position
// that says the deleted lines are stored.
func (w *Writer) purge(logID string) error {
	if _, ok := w.manifest.Logs[logID]; ok {
		delete(w.manifest.Logs, logID)
		if err := w.manifest.Save(w.data); err != nil {
			return err
		}
	}
	for _, ds := range []string{Events, Unparsed, Combats, Encounters} {
		parts, err := logParts(w.data, ds, logID)
		if err != nil {
			return err
		}
		for _, p := range parts {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	return purgeCopiesOf(w.data, logID)
}

// Resume returns where a previous run stopped writing this log, if anywhere.
func Resume(data, logID string) (source.Position, bool, error) {
	m, err := LoadManifest(data)
	if err != nil {
		return source.Position{}, false, err
	}
	st, ok := m.Logs[logID]
	return st.Position, ok, nil
}

// partKey groups buffered rows by date partition and log id (a log can
// change id mid-run when the file is truncated or replaced).
func partKey(t time.Time, logID string) string { return t.Format("2006-01-02") + "|" + logID }

func (w *Writer) added() {
	if w.buffered == 0 {
		w.oldest = time.Now()
	}
	w.buffered++
}

// Event implements enrich.Sink.
func (w *Writer) Event(ev *model.Event) error {
	d := partKey(ev.TS, ev.LogID)
	if ev.Type == model.Unknown {
		w.unparsed[d] = append(w.unparsed[d], UnparsedRow{LogID: ev.LogID, LineNo: ev.LineNo, TS: ev.TS, Raw: ev.Raw})
	} else {
		w.events[d] = append(w.events[d], eventRow(ev))
	}
	w.added()
	return nil
}

// CombatStart implements enrich.Sink (nothing is stored until the fight ends).
func (w *Writer) CombatStart(*enrich.Combat) error { return nil }

// CombatEnd implements enrich.Sink.
func (w *Writer) CombatEnd(c *enrich.Combat) error {
	d := partKey(c.Start, c.LogID)
	w.combats[d] = append(w.combats[d], combatRow(c))
	w.added()
	return nil
}

// EncounterEnd implements enrich.Sink.
func (w *Writer) EncounterEnd(e *enrich.Encounter) error {
	d := partKey(e.Start, e.LogID)
	w.encounters[d] = append(w.encounters[d], encounterRow(e))
	w.added()
	return nil
}

// Progress records that every line up to pos has been handed to the sink,
// and flushes if a limit is reached.
func (w *Writer) Progress(pos source.Position, logID string) error {
	if logID != w.logID {
		// The file was truncated or replaced and is read again from line 1
		// under a new id: drop anything stored for that id, then carry on.
		// Buffered rows keep their own log ids.
		if err := w.purge(logID); err != nil {
			return err
		}
		// The old log is read to its end. That goes into the manifest with
		// the next flush, which also writes its last rows.
		if w.pos != (source.Position{}) {
			w.finished = append(w.finished, finished{w.logID, w.state()})
		}
		w.logID = logID
	}
	w.pos = pos
	return w.Tick()
}

// Tick flushes if the oldest buffered row is older than MaxAge or the
// buffer is full. Call it while following a quiet log.
func (w *Writer) Tick() error {
	if w.buffered >= w.opt.MaxRows || (w.buffered > 0 && time.Since(w.oldest) >= w.opt.MaxAge) {
		return w.Flush()
	}
	return nil
}

// FlushEnded flushes if an encounter has ended since the last flush, so
// its post-fight analysis can be read at once. Call it when the reader has
// caught up with a followed log (a batch boundary), not during bulk imports.
func (w *Writer) FlushEnded() error {
	if len(w.encounters) > 0 {
		return w.Flush()
	}
	return w.Tick()
}

// Flush writes all buffered rows and then records the resume position.
func (w *Writer) Flush() error {
	if err := flushMap(w, Events, w.events, func(r EventRow) int64 { return r.LineNo }); err != nil {
		return err
	}
	if err := flushMap(w, Unparsed, w.unparsed, func(r UnparsedRow) int64 { return r.LineNo }); err != nil {
		return err
	}
	if err := flushMap(w, Combats, w.combats, func(r CombatRow) int64 { return r.CombatID }); err != nil {
		return err
	}
	if err := flushMap(w, Encounters, w.encounters, func(r EncounterRow) int64 { return r.EncounterID }); err != nil {
		return err
	}
	w.reset()
	if w.pos == (source.Position{}) {
		return nil
	}
	for _, f := range w.finished {
		w.manifest.Logs[f.logID] = f.state
	}
	w.finished = nil
	w.manifest.Logs[w.logID] = w.state()
	return w.manifest.Save(w.data)
}

type finished struct {
	logID string
	state LogState
}

func (w *Writer) state() LogState {
	return LogState{Path: w.logPath, Character: w.character, Server: w.server, Position: w.pos, UpdatedAt: time.Now().UTC()}
}

func flushMap[T any](w *Writer, dataset string, m map[string][]T, key func(T) int64) error {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rows := m[k]
		if len(rows) == 0 {
			continue
		}
		d, logID, _ := strings.Cut(k, "|")
		sort.SliceStable(rows, func(i, j int) bool { return key(rows[i]) < key(rows[j]) })
		dir := partitionDir(w.data, dataset, w.character, w.server, d)
		if _, err := writeFile(dir, partName(logID, key(rows[0]), key(rows[len(rows)-1])), rows); err != nil {
			return err
		}
		w.Files++
	}
	return nil
}

// Close flushes everything.
func (w *Writer) Close() error { return w.Flush() }

// WritePlayers merges players into <data>/players/character=X/server=Y/players.parquet.
func WritePlayers(data, character, server string, players []enrich.Player) error {
	dir := partitionDir(data, Players, character, server, "")
	path := filepath.Join(dir, "players.parquet")
	byName := map[string]PlayerRow{}
	if old, err := pq.ReadFile[PlayerRow](path); err == nil {
		for _, p := range old {
			byName[p.Name] = p
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for _, p := range players {
		r := byName[p.Name]
		r.Name = p.Name
		if p.Class != "" {
			r.Class, r.Level = p.Class, int64(p.Level)
		}
		if r.Source == "" || r.Source == "heal" {
			r.Source = p.Source
		}
		byName[p.Name] = r
	}
	rows := make([]PlayerRow, 0, len(byName))
	for _, r := range byName {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	tmp, err := writeFile(dir, "players.parquet.new", rows)
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
