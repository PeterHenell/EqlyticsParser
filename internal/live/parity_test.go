package live

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/metrics"
	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
)

// TestRealtimeEqualsDuckDB is the phase 4 exit check: for every encounter
// of the excerpt, the realtime aggregator's per-actor damage done, damage
// taken, healing and overheal equal the DuckDB queries over the stored
// Parquet files, and so do the durations behind DPS.
func TestRealtimeEqualsDuckDB(t *testing.T) {
	in, err := os.ReadFile("../../testdata/sample-excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "eqlog_Anamorf_aradune.txt")
	os.WriteFile(path, in, 0o644)
	data := filepath.Join(dir, "data")

	agg := NewAggregator()
	if _, err := ingest.Run(context.Background(), ingest.Options{Path: path, Data: data, Sinks: []enrich.Sink{agg}}); err != nil {
		t.Fatal(err)
	}
	hist := agg.History()
	if len(hist) < 5 {
		t.Fatalf("only %d encounters in the excerpt", len(hist))
	}
	db, err := duck.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	query := func(sql string, args ...any) map[string][2]int64 {
		t.Helper()
		r, err := db.Query(ctx, sql, args...)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][2]int64{}
		for _, row := range r.Rows {
			v := [2]int64{toInt(row[1]), 0}
			if len(row) > 2 {
				v[1] = toInt(row[2])
			}
			if v != ([2]int64{}) {
				out[row[0].(string)] = v
			}
		}
		return out
	}
	rows := func(list []Row) map[string][2]int64 {
		out := map[string][2]int64{}
		for _, r := range list {
			out[r.Actor] = [2]int64{r.Total, r.Overheal}
		}
		return out
	}
	compare := func(what string, id int64, live, sql map[string][2]int64) {
		t.Helper()
		if len(live) != len(sql) {
			t.Errorf("encounter %d %s: %d actors live, %d in DuckDB\nlive %v\nsql  %v", id, what, len(live), len(sql), live, sql)
			return
		}
		for k, v := range live {
			if sql[k] != v {
				t.Errorf("encounter %d %s %q: live %v, DuckDB %v", id, what, k, v, sql[k])
			}
		}
	}
	checked := 0
	for _, h := range hist {
		compare("damage", h.ID, rows(h.Damage), query(metrics.DamageDoneByActorSQL, h.LogID, h.ID))
		compare("taken", h.ID, rows(h.Taken), query(metrics.DamageTakenByActorSQL, h.LogID, h.ID))
		compare("healing", h.ID, rows(h.HealingByActor), query(metrics.HealingByActorSQL, h.LogID, h.ID))
		r, err := db.Query(ctx, metrics.EncounterDurationSQL, h.LogID, h.ID)
		if err != nil || len(r.Rows) != 1 || toInt(r.Rows[0][0]) != h.DurationS {
			t.Errorf("encounter %d duration: live %d, DuckDB %v (%v)", h.ID, h.DurationS, r, err)
		}
		if len(h.Damage) > 0 {
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no encounter had damage")
	}
}

func toInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int32:
		return int64(x)
	case float64:
		return int64(x)
	case nil:
		return 0
	}
	switch x := v.(type) {
	case interface{ Int64() int64 }:
		return x.Int64()
	}
	return -1
}
