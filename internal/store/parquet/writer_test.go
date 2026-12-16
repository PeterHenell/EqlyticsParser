package parquet

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pq "github.com/parquet-go/parquet-go"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/pipeline"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// importLog runs the pipeline over path into data, like "parse -out".
func importLog(t *testing.T, data, path string, fresh bool, maxRows int) *pipeline.Enrichment {
	t.Helper()
	logID, err := source.LogID(path)
	if err != nil {
		t.Fatal(err)
	}
	var from source.Position
	if !fresh {
		if p, ok, err := Resume(data, logID); err != nil {
			t.Fatal(err)
		} else if ok {
			from = p
		}
	}
	w, err := NewWriter(data, logID, path, "Anamorf", "aradune", from == (source.Position{}), Options{MaxRows: maxRows})
	if err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(context.Background(), pipeline.Config{
		Path: path, From: from, Enrich: enrich.Config{Character: "Anamorf", Server: "aradune"},
		Progress: w.Progress,
	}, w)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := WritePlayers(data, "Anamorf", "aradune", res.Players()); err != nil {
		t.Fatal(err)
	}
	return res
}

func countRows[T any](t *testing.T, data, dataset string) (rows int, files int) {
	t.Helper()
	filepath.WalkDir(filepath.Join(data, dataset), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".parquet") {
			r, err := pq.ReadFile[T](p)
			if err != nil {
				t.Fatal(err)
			}
			rows += len(r)
			files++
		}
		return nil
	})
	return
}

func excerptLog(t *testing.T) (dir, path string) {
	t.Helper()
	in, err := os.ReadFile("../../../testdata/sample-excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	path = filepath.Join(dir, "eqlog_Anamorf_aradune.txt")
	if err := os.WriteFile(path, in, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func TestWriteResumeFreshCompact(t *testing.T) {
	dir, path := excerptLog(t)
	data := filepath.Join(dir, "data")
	res := importLog(t, data, path, false, 500) // small flushes: many files
	ev, evFiles := countRows[EventRow](t, data, Events)
	un, _ := countRows[UnparsedRow](t, data, Unparsed)
	if int64(ev+un) != res.Lines || ev == 0 || un == 0 {
		t.Fatalf("events %d + unparsed %d != lines %d", ev, un, res.Lines)
	}
	if evFiles < 3 {
		t.Fatalf("expected several event files, got %d", evFiles)
	}
	cb, _ := countRows[CombatRow](t, data, Combats)
	en, _ := countRows[EncounterRow](t, data, Encounters)
	pl, _ := countRows[PlayerRow](t, data, Players)
	if cb == 0 || en == 0 || pl == 0 {
		t.Fatalf("combats %d encounters %d players %d", cb, en, pl)
	}
	// Hive layout.
	if _, err := os.Stat(filepath.Join(data, Events, "character=Anamorf", "server=aradune", "date=2023-08-15")); err != nil {
		t.Errorf("partition dir: %v", err)
	}

	// Second run resumes at the end: nothing new.
	importLog(t, data, path, false, 500)
	if n, _ := countRows[EventRow](t, data, Events); n != ev {
		t.Fatalf("resume duplicated rows: %d -> %d", ev, n)
	}

	// Appended lines are added on the next run.
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("[Sun Aug 27 23:00:00 2023] You slash a rat for 10 points of damage.\n")
	f.Close()
	importLog(t, data, path, false, 500)
	if n, _ := countRows[EventRow](t, data, Events); n != ev+1 {
		t.Fatalf("append: %d -> %d", ev, n)
	}

	// Fresh re-import replaces, never duplicates.
	importLog(t, data, path, true, 500)
	if n, _ := countRows[EventRow](t, data, Events); n != ev+1 {
		t.Fatalf("fresh: %d -> %d", ev+1, n)
	}
	if n, _ := countRows[CombatRow](t, data, Combats); n < cb {
		t.Fatalf("fresh combats %d < %d", n, cb)
	}

	// Compaction: one file per partition and log, same rows, sorted.
	st, err := Compact(data)
	if err != nil {
		t.Fatal(err)
	}
	n, files := countRows[EventRow](t, data, Events)
	if n != ev+1 || st.FilesIn <= st.FilesOut {
		t.Fatalf("compact: rows %d files %d stats %+v", n, files, st)
	}
	parts, _ := groupParts(filepath.Join(data, Events))
	for k, p := range parts {
		if len(p) != 1 {
			t.Errorf("%v has %d files after compaction", k, len(p))
		}
		rows, _ := pq.ReadFile[EventRow](p[0])
		for i := 1; i < len(rows); i++ {
			if rows[i].LineNo < rows[i-1].LineNo {
				t.Fatalf("%s not sorted", p[0])
			}
		}
	}
	if st2, _ := Compact(data); st2.FilesIn != 0 {
		t.Errorf("second compaction did work: %+v", st2)
	}
}

func TestEventRowValues(t *testing.T) {
	dir, path := excerptLog(t)
	data := filepath.Join(dir, "data")
	importLog(t, data, path, true, 0)
	var heal, dmg *EventRow
	filepath.WalkDir(filepath.Join(data, Events), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rows, _ := pq.ReadFile[EventRow](p)
		for i := range rows {
			r := &rows[i]
			if heal == nil && r.EventType == "heal" && r.Intended != nil && *r.Overheal > 0 {
				heal = r
			}
			if dmg == nil && r.EventType == "spell_damage" && len(r.Modifiers) > 0 {
				dmg = r
			}
		}
		return nil
	})
	if heal == nil || *heal.Overheal != *heal.Intended-*heal.Amount {
		t.Errorf("heal row %+v", heal)
	}
	if dmg == nil || dmg.Amount == nil || dmg.Spell == "" || dmg.CombatID == 0 || dmg.TS.Year() != 2023 {
		t.Errorf("damage row %+v", dmg)
	}
	if dmg != nil && dmg.TS.Location() != time.UTC {
		t.Errorf("ts location %v", dmg.TS.Location())
	}
}

func TestFlushEnded(t *testing.T) {
	data := t.TempDir()
	w, err := NewWriter(data, "log1", "x.txt", "Anamorf", "aradune", true, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2023, 8, 27, 20, 0, 0, 0, time.UTC)
	w.CombatEnd(&enrich.Combat{LogID: "log1", CombatID: 1, EncounterID: 1, Start: ts, End: ts, Enemy: "a rat"})
	if err := w.FlushEnded(); err != nil {
		t.Fatal(err)
	}
	if n, _ := countRows[CombatRow](t, data, Combats); n != 0 {
		t.Fatalf("flushed before the encounter ended: %d combats", n)
	}
	w.EncounterEnd(&enrich.Encounter{LogID: "log1", EncounterID: 1, Start: ts, End: ts, PrimaryEnemy: "a rat"})
	if err := w.FlushEnded(); err != nil {
		t.Fatal(err)
	}
	cb, _ := countRows[CombatRow](t, data, Combats)
	en, _ := countRows[EncounterRow](t, data, Encounters)
	if cb != 1 || en != 1 {
		t.Fatalf("after the encounter ended: combats %d encounters %d", cb, en)
	}
}
