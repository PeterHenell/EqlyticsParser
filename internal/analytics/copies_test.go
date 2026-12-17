package analytics

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

func TestRenameMergeUndoReparse(t *testing.T) {
	in, err := os.ReadFile("../../testdata/sample-excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "eqlog_Anamorf_aradune.txt")
	os.WriteFile(path, in, 0o644)
	data := filepath.Join(dir, "data")
	ctx := context.Background()
	if _, err := ingest.Run(ctx, ingest.Options{Path: path, Data: data}); err != nil {
		t.Fatal(err)
	}
	db, err := duck.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Service{DB: db}

	list := func() []EncounterRow {
		t.Helper()
		l, err := s.Encounters(ctx, Filter{}, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		return l.Rows
	}
	before := list()
	if len(before) < 3 {
		t.Fatalf("need 3 encounters, have %d", len(before))
	}
	orig := before[len(before)-1]
	origDetail, err := s.Encounter(ctx, orig.LogID, orig.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Rename: a copy replaces the original in the list, with the same numbers.
	c, err := s.Rename(ctx, orig.LogID, orig.ID, "  Dummy   test  1 ")
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsCopy || c.Name != "Dummy test 1" || c.LogID == orig.LogID || c.DamageDealt != orig.DamageDealt {
		t.Fatalf("copy %+v", c)
	}
	after := list()
	if len(after) != len(before) {
		t.Fatalf("list %d -> %d", len(before), len(after))
	}
	for _, r := range after {
		if r.LogID == orig.LogID && r.ID == orig.ID {
			t.Fatal("original still listed")
		}
	}
	cd, err := s.Encounter(ctx, c.LogID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cd.Damage) != len(origDetail.Damage) || len(cd.Fights) != len(origDetail.Fights) || cd.Damage[0].Total != origDetail.Damage[0].Total ||
		cd.Damage[0].Hits != origDetail.Damage[0].Hits {
		t.Fatalf("copy detail differs: %+v vs %+v", cd.Damage, origDetail.Damage)
	}
	// The enemy filter finds names too.
	if l, _ := s.Encounters(ctx, Filter{Enemy: "dummy TEST"}, 0, 0); len(l.Rows) != 1 || l.Rows[0].LogID != c.LogID {
		t.Fatalf("filter by name %+v", l.Rows)
	}
	// Renaming a copy keeps it.
	if c2, err := s.Rename(ctx, c.LogID, c.ID, "Dummy test 2"); err != nil || c2.LogID != c.LogID || c2.Name != "Dummy test 2" {
		t.Fatalf("rename copy %+v %v", c2, err)
	}
	if _, err := s.Rename(ctx, c.LogID, c.ID, strings.Repeat("x", MaxNameLen+1)); err == nil {
		t.Error("long name accepted")
	}

	// Merge the copy with two more encounters.
	a, b := before[0], before[1]
	m, err := s.Merge(ctx, []parquet.EncounterRef{{LogID: c.LogID, ID: c.ID}, {LogID: a.LogID, ID: a.ID}, {LogID: b.LogID, ID: b.ID}}, "Three")
	if err != nil {
		t.Fatal(err)
	}
	if m.DamageDealt != orig.DamageDealt+a.DamageDealt+b.DamageDealt || m.DurationS != orig.DurationS+a.DurationS+b.DurationS {
		t.Fatalf("merge sums %+v", m)
	}
	if n := len(list()); n != len(before)-2 {
		t.Fatalf("after merge %d rows, want %d", n, len(before)-2)
	}
	md, err := s.Encounter(ctx, m.LogID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, x := range md.Damage {
		sum += x.Total
	}
	var want int64
	for _, ref := range []EncounterRow{orig, a, b} {
		d, _ := s.Encounter(ctx, ref.LogID, ref.ID)
		for _, x := range d.Damage {
			want += x.Total
		}
	}
	if sum != want {
		t.Errorf("merged damage %d, want %d", sum, want)
	}

	// Undo the merge: the renamed copy and the two others come back.
	if _, err := s.DeleteCopy(ctx, m.LogID, m.ID); err != nil {
		t.Fatal(err)
	}
	if n := len(list()); n != len(before) {
		t.Fatalf("after undo %d rows, want %d", n, len(before))
	}

	// Merge again, then reparse: every copy of that log is gone.
	if _, err := s.Merge(ctx, []parquet.EncounterRef{{LogID: c.LogID, ID: c.ID}, {LogID: a.LogID, ID: a.ID}}, "Again"); err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.Run(ctx, ingest.Options{Path: path, Data: data, Fresh: true}); err != nil {
		t.Fatal(err)
	}
	got := list()
	if len(got) != len(before) {
		t.Fatalf("after reparse %d rows, want %d", len(got), len(before))
	}
	for _, r := range got {
		if r.IsCopy || r.Name != "" {
			t.Fatalf("copy survived reparse: %+v", r)
		}
	}
}
