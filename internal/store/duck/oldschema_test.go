package duck

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	pq "github.com/parquet-go/parquet-go"
)

// Data written before copies existed has no name/sources columns.
func TestEncountersViewAddsCopyColumns(t *testing.T) {
	type oldRow struct {
		LogID       string `parquet:"log_id"`
		EncounterID int64  `parquet:"encounter_id"`
	}
	data := t.TempDir()
	dir := filepath.Join(data, "encounters", "character=A", "server=b", "date=2024-01-01")
	os.MkdirAll(dir, 0o755)
	if err := pq.WriteFile(filepath.Join(dir, "part-ab-1-1.parquet"), []oldRow{{"ab", 1}}); err != nil {
		t.Fatal(err)
	}
	db, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r, err := db.Query(context.Background(), `SELECT log_id, name, sources FROM encounters
WHERE (log_id || ':' || encounter_id::VARCHAR) NOT IN (SELECT unnest(sources) FROM encounters)`)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 1 || r.Rows[0][1] != nil {
		t.Fatalf("rows %v", r.Rows)
	}
}
