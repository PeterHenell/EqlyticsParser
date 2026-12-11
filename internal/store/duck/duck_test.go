package duck

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/pipeline"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
	store "github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

func TestQueryViews(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")

	// Views appear once files exist.
	db, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if len(db.Views()) != 0 {
		t.Fatalf("views before data: %v", db.Views())
	}

	in, err := os.ReadFile("../../../testdata/sample-excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "eqlog_Anamorf_aradune.txt")
	os.WriteFile(path, in, 0o644)
	logID, _ := source.LogID(path)
	w, err := store.NewWriter(data, logID, path, "Anamorf", "aradune", true, store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(context.Background(), pipeline.Config{Path: path, Progress: w.Progress,
		Enrich: enrich.Config{Character: "Anamorf", Server: "aradune"}}, w)
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	store.WritePlayers(data, "Anamorf", "aradune", res.Players())

	ctx := context.Background()
	r, err := db.Query(ctx, `SELECT (SELECT count(*) FROM events) + (SELECT count(*) FROM unparsed), (SELECT count(*) FROM players)`)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Rows[0][0].(int64); got != res.Lines {
		t.Errorf("events+unparsed = %d, want %d", got, res.Lines)
	}
	if len(db.Views()) != 5 {
		t.Errorf("views %v", db.Views())
	}

	// Partition columns and types.
	r, err = db.Query(ctx, `SELECT DISTINCT character, server, typeof(date), typeof(ts), typeof(modifiers) FROM events`)
	if err != nil {
		t.Fatal(err)
	}
	row := r.Rows[0]
	if row[0] != "Anamorf" || row[1] != "aradune" || row[2] != "DATE" || row[3] != "TIMESTAMP" || row[4] != "VARCHAR[]" {
		t.Errorf("columns %v", row)
	}

	// Fights join back to their events; damage in combats equals event sums.
	r, err = db.Query(ctx, `
		SELECT c.combat_id, c.damage_dealt, sum(e.amount)
		FROM combats c JOIN events e USING (log_id, combat_id)
		WHERE e.target = c.enemy AND e.event_type IN ('melee','spell_damage','proc','damage_shield','dot')
		GROUP BY ALL HAVING c.damage_dealt <> sum(e.amount)`)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 0 {
		t.Errorf("combat totals differ from events: %v", r.Rows)
	}

	// Timestamps come back as written (wall clock of the log).
	r, err = db.Query(ctx, `SELECT min(ts) FROM events`)
	if err != nil {
		t.Fatal(err)
	}
	if ts := r.Rows[0][0].(time.Time); ts.Format("2006-01-02 15:04:05") != "2023-08-15 21:41:03" {
		t.Errorf("min ts %v", ts)
	}
}
