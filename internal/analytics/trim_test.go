package analytics

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// A dummy test across midnight: slashes for 0-20 s, a DoT ticking every
// 6 s until 60 s. Ten minutes later, a mob that dies.
func dummyLog() string {
	t0 := time.Date(2026, 12, 20, 23, 59, 50, 0, time.UTC)
	var b strings.Builder
	line := func(s int, text string) {
		fmt.Fprintf(&b, "[%s] %s\n", t0.Add(time.Duration(s)*time.Second).Format("Mon Jan 02 15:04:05 2006"), text)
	}
	for s := 0; s <= 60; s++ {
		if s <= 20 && s%2 == 0 {
			line(s, "You slash a training dummy for 100 points of damage.")
		}
		if s%6 == 0 {
			line(s, "A training dummy has taken 50 damage from your Flashblood.")
		}
		if s == 10 || s == 30 {
			line(s, "You healed Anamorf for 70 (100) hit points by Mending.")
		}
	}
	line(600, "You slash a rat for 10 points of damage.")
	line(605, "A rat bites YOU for 5 points of damage.")
	line(609, "You slash a rat for 10 points of damage.")
	line(609, "You have slain a rat!")
	line(700, "You begin casting Gate.")
	return b.String()
}

func TestTrim(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "eqlog_Anamorf_aradune.txt")
	os.WriteFile(path, []byte(dummyLog()), 0o644)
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
	if len(before) != 2 {
		t.Fatalf("encounters %+v", before)
	}
	rat, dummy := before[0], before[1]
	if dummy.DurationS != 61 || dummy.DamageDealt != 1100+550 {
		t.Fatalf("dummy %+v", dummy)
	}

	a, err := s.Activity(ctx, dummy.LogID, dummy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if a.Span != 61 || a.LastAttack != 20 || len(a.Segments) != 1 || a.Seconds[0].Direct != 100 || a.Seconds[0].DoT != 50 {
		t.Fatalf("activity %+v", a)
	}

	// Cut the DoT tail and the first 4 seconds: slashes at 4..20, ticks at
	// 6, 12 and 18, and the heal at 10.
	c, err := s.Trim(ctx, dummy.LogID, dummy.ID, 4, 21, "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Trimmed a training dummy" || !c.IsCopy || c.DurationS != 17 || c.DamageDealt != 900+150 ||
		c.Healing != 70 || c.Overheal != 30 || !c.Start.Equal(dummy.Start.Add(4*time.Second)) {
		t.Fatalf("trimmed %+v", c)
	}
	d, err := s.Encounter(ctx, c.LogID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Damage) != 1 || d.Damage[0].Total != c.DamageDealt || len(d.Fights) != 1 || d.Fights[0].DamageDealt != c.DamageDealt ||
		d.Fights[0].DurationS != 17 || d.Healing[0].Effective != 70 || len(d.Timeline.Raid) != 17 {
		t.Fatalf("trimmed detail %+v %+v", d.Damage, d.Fights)
	}
	// The original is unchanged and still listed.
	after := list()
	if len(after) != 3 {
		t.Fatalf("list %+v", after)
	}
	if o, _ := s.row(ctx, dummy.LogID, dummy.ID); o.DamageDealt != dummy.DamageDealt || o.DurationS != 61 || o.Name != "" {
		t.Fatalf("original changed %+v", o)
	}

	// A trimmed one can be trimmed again, and the prefix is not repeated.
	c2, err := s.Trim(ctx, c.LogID, c.ID, 0, 5, "")
	if err != nil || c2.Name != "Trimmed a training dummy" || c2.DurationS != 5 || c2.DamageDealt != 350 {
		t.Fatalf("again %+v %v", c2, err)
	}

	// Start only: the end keeps the kill.
	r, err := s.Trim(ctx, rat.LogID, rat.ID, 5, 10, "Rat")
	if err != nil || r.Name != "Rat" || r.Kills != 1 || r.DamageDealt != 10 || r.DamageTaken != 5 || r.DurationS != 5 {
		t.Fatalf("rat %+v %v", r, err)
	}
	// End only: the kill is gone.
	if r, err = s.Trim(ctx, rat.LogID, rat.ID, 0, 9, "Rat"); err != nil || r.Kills != 0 || r.DamageDealt != 10 {
		t.Fatalf("rat %+v %v", r, err)
	}

	// A merge: the time between its encounters does not count, trimmed or not.
	m, err := s.Merge(ctx, []parquet.EncounterRef{{LogID: dummy.LogID, ID: dummy.ID}, {LogID: rat.LogID, ID: rat.ID}}, "Both")
	if err != nil {
		t.Fatal(err)
	}
	if a, err = s.Activity(ctx, m.LogID, m.ID); err != nil || a.Span != 610 || len(a.Segments) != 2 || a.Segments[1] != (parquet.Segment{From: 600, To: 610}) {
		t.Fatalf("merge activity %+v %v", a, err)
	}
	mt, err := s.Trim(ctx, m.LogID, m.ID, 51, 605, "")
	if err != nil || mt.DurationS != 15 || mt.DamageDealt != 100+10 || mt.Name != "Trimmed Both" {
		t.Fatalf("trimmed merge %+v %v", mt, err)
	}
	if mt, err = s.Trim(ctx, mt.LogID, mt.ID, 5, 554, ""); err != nil || mt.DurationS != 10 {
		t.Fatalf("trimmed merge again %+v %v", mt, err)
	}

	n := len(list())
	for _, x := range [][2]int64{{0, 61}, {-1, 5}, {5, 5}, {0, 62}} {
		if _, err := s.Trim(ctx, dummy.LogID, dummy.ID, x[0], x[1], ""); err == nil {
			t.Errorf("trim %v accepted", x)
		}
	}
	if _, err := s.Trim(ctx, dummy.LogID, dummy.ID, 55, 60, ""); err != parquet.ErrEmptyTrim {
		t.Errorf("empty part: %v", err)
	}
	if _, err := s.Trim(ctx, dummy.LogID, 999999, 0, 5, "x"); err != ErrNotFound {
		t.Errorf("unknown encounter: %v", err)
	}
	if len(list()) != n {
		t.Error("a refused trim left a copy behind")
	}

	// Reparse: trimmed copies go like other copies.
	if _, err := ingest.Run(ctx, ingest.Options{Path: path, Data: data, Fresh: true}); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != 2 {
		t.Fatalf("after reparse %+v", got)
	}
}
