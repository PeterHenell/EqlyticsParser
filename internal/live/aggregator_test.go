package live

import (
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/parser"
)

var t0 = time.Date(2023, 8, 15, 21, 0, 0, 0, time.UTC)

func feed(t *testing.T, a *Aggregator, lines []struct {
	sec  int
	body string
}) {
	t.Helper()
	en := enrich.New(enrich.Config{LogID: "L", Character: "Anamorf", Roster: []enrich.Player{{Name: "Kolovrat"}, {Name: "Bonerol"}}}, a)
	for i, l := range lines {
		ev := parser.Parse(t0.Add(time.Duration(l.sec)*time.Second), l.body)
		ev.LineNo = int64(i + 1)
		if err := en.Process(&ev); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSnapshotDuringFight(t *testing.T) {
	a := NewAggregator()
	wall := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a.wall = func() time.Time { return wall }
	feed(t, a, []struct {
		sec  int
		body string
	}{
		{0, "You hit a rat for 100 points of fire damage by Spark."},
		{0, "Kolovrat slashes a rat for 50 points of damage."},
		{5, "a rat bites Kolovrat for 30 points of damage."},
		{6, "Bonerol healed Kolovrat for 20 (30) hit points by Heal."},
		{12, "You hit a rat for 200 points of fire damage by Spark."},
		{19, "Anamorf`s pet bites a rat for 10 points of damage."},
	})
	s := a.Snapshot()
	e := s.Encounter
	if e == nil || !e.Active || e.PrimaryEnemy != "a rat" || e.DurationS != 20 || e.TotalDamage != 360 {
		t.Fatalf("encounter %+v", e)
	}
	if e.Damage[0].Actor != "Anamorf" || e.Damage[0].Total != 310 || e.Damage[0].Rate != 15.5 {
		t.Errorf("top damage %+v (pet should count for its owner)", e.Damage[0])
	}
	// Rolling window covers seconds 10..19: 200 + 10 for Anamorf.
	if e.Damage[0].Rolling != 21 {
		t.Errorf("rolling %v, want 21", e.Damage[0].Rolling)
	}
	if len(e.Taken) != 1 || e.Taken[0].Actor != "Kolovrat" || e.Taken[0].Total != 30 {
		t.Errorf("taken %+v", e.Taken)
	}
	if len(e.Healing) != 1 || e.Healing[0].Total != 20 || e.Healing[0].Overheal != 10 || e.TotalOverheal != 10 {
		t.Errorf("healing %+v", e.Healing)
	}
	if len(e.Spells) != 1 || e.Spells[0].Spell != "Heal" {
		t.Errorf("spells %+v", e.Spells)
	}
	if sr := e.Series; sr == nil || sr.Step != 1 || len(sr.Raid) != 20 || sr.Raid[12] != 200 ||
		len(sr.Actors) != 2 || sr.Actors[0] != "Anamorf" || sr.Points[0][19] != 10 {
		t.Errorf("series %+v", sr)
	}
	// 30 s of wall time later the rolling DPS has decayed.
	wall = wall.Add(30 * time.Second)
	if r := a.Snapshot().Encounter.Damage[0].Rolling; r != 0 {
		t.Errorf("rolling after quiet period %v", r)
	}
}

func TestEncounterEndAndFeed(t *testing.T) {
	a := NewAggregator()
	feed(t, a, []struct {
		sec  int
		body string
	}{
		{0, "Kolovrat slashes a rat for 50 points of damage."},
		{1, "a rat has been slain by Kolovrat!"},
		{40, "Kolovrat slashes a snake for 5 points of damage."},
	})
	s := a.Snapshot()
	if len(s.Recent) != 1 || s.Recent[0].PrimaryEnemy != "a rat" || s.Recent[0].Kills != 1 || s.Recent[0].Damage != nil {
		t.Errorf("recent %+v", s.Recent)
	}
	if s.Encounter.PrimaryEnemy != "a snake" || !s.Encounter.Active {
		t.Errorf("current %+v", s.Encounter)
	}
	if len(s.Feed) != 1 || s.Feed[0].Kind != "kill" || s.Feed[0].Actor != "a rat" {
		t.Errorf("feed %+v", s.Feed)
	}
	if len(s.Session.Damage) != 1 || s.Session.Damage[0].Total != 55 {
		t.Errorf("session %+v", s.Session.Damage)
	}
}
