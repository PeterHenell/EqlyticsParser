package analytics

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
)

func newService(t *testing.T) *Service {
	t.Helper()
	in, err := os.ReadFile("../../testdata/sample-excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "eqlog_Anamorf_aradune.txt")
	os.WriteFile(path, in, 0o644)
	data := filepath.Join(dir, "data")
	if _, err := ingest.Run(context.Background(), ingest.Options{Path: path, Data: data}); err != nil {
		t.Fatal(err)
	}
	db, err := duck.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &Service{DB: db}
}

func TestEmptyDataFolder(t *testing.T) {
	db, err := duck.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Service{DB: db}
	ctx := context.Background()
	if o, err := s.Overview(ctx); err != nil || len(o) != 0 {
		t.Errorf("overview %v %v", o, err)
	}
	if l, err := s.Encounters(ctx, Filter{}, 0, 0); err != nil || l.Total != 0 {
		t.Errorf("list %v %v", l, err)
	}
	if _, err := s.Encounter(ctx, "x", 1); err != ErrNotFound {
		t.Errorf("detail err %v", err)
	}
	if c, err := s.Coverage(ctx, Filter{}); err != nil || c.Lines != 0 {
		t.Errorf("coverage %v %v", c, err)
	}
}

func TestAnalytics(t *testing.T) {
	s := newService(t)
	ctx := context.Background()

	ov, err := s.Overview(ctx)
	if err != nil || len(ov) != 1 || ov[0].Character != "Anamorf" || ov[0].Encounters == 0 {
		t.Fatalf("overview %+v %v", ov, err)
	}
	all, err := s.Encounters(ctx, Filter{}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != ov[0].Encounters || int64(len(all.Rows)) != all.Total {
		t.Fatalf("list total %d rows %d err %v", all.Total, len(all.Rows), err)
	}
	for i := 1; i < len(all.Rows); i++ {
		if all.Rows[i].Start.After(all.Rows[i-1].Start) {
			t.Fatal("list not newest first")
		}
	}
	// Filters.
	top := all.Rows[0]
	for _, r := range all.Rows {
		if r.DamageDealt > top.DamageDealt {
			top = r
		}
	}
	enemy := strings.ToUpper(top.PrimaryEnemy[:4])
	byEnemy, _ := s.Encounters(ctx, Filter{Enemy: enemy}, 0, 0)
	if byEnemy.Total == 0 || byEnemy.Total > all.Total {
		t.Errorf("enemy filter %q: %d of %d", enemy, byEnemy.Total, all.Total)
	}
	if l, _ := s.Encounters(ctx, Filter{Character: "Nobody"}, 0, 0); l.Total != 0 {
		t.Errorf("character filter: %d", l.Total)
	}
	if l, _ := s.Encounters(ctx, Filter{MinDuration: 1 << 40}, 0, 0); l.Total != 0 {
		t.Errorf("duration filter: %d", l.Total)
	}
	if l, _ := s.Encounters(ctx, Filter{From: "2099-01-01"}, 0, 0); l.Total != 0 {
		t.Errorf("date filter: %d", l.Total)
	}
	if l, _ := s.Encounters(ctx, Filter{}, 2, 1); len(l.Rows) != 2 || l.Rows[0].ID != all.Rows[1].ID || l.Total != all.Total {
		t.Errorf("paging %+v", l)
	}

	// Detail of the biggest encounter adds up to the encounter totals.
	d, err := s.Encounter(ctx, top.LogID, top.ID)
	if err != nil {
		t.Fatal(err)
	}
	var dmg, heal, over, spellDmg, tl float64
	for _, a := range d.Damage {
		dmg += float64(a.Total)
		if a.Hits == 0 || a.MaxHit <= 0 {
			t.Errorf("actor %+v", a)
		}
	}
	for _, h := range d.Healing {
		heal += float64(h.Effective)
		over += float64(h.Overheal)
	}
	for _, sp := range d.DamageSpells {
		spellDmg += float64(sp.Total)
	}
	for _, v := range d.Timeline.Raid {
		tl += v * float64(d.Timeline.Step)
	}
	if int64(dmg) != top.DamageDealt || int64(heal) != top.Healing || int64(over) != top.Overheal {
		t.Errorf("detail sums dmg %v heal %v over %v, encounter %+v", dmg, heal, over, top)
	}
	var typeDmg, skillMiss, typeMiss, actorMiss int64
	for _, ty := range d.DamageTypes {
		typeDmg += ty.Total
		typeMiss += ty.Misses
		if ty.Type == "" || ty.Crits > ty.Hits || ty.CritTotal > ty.Total {
			t.Errorf("type row %+v", ty)
		}
	}
	melee := false
	for _, sp := range d.DamageSpells {
		skillMiss += sp.Misses
		if sp.Type == "Melee" && strings.HasPrefix(sp.Spell, "Melee: ") && sp.Misses > 0 && sp.Count > 0 {
			melee = true // hits and misses of one melee skill on the same row
		}
		if sp.Count > 0 && (sp.Min <= 0 || sp.Min > sp.Max) {
			t.Errorf("skill row %+v", sp)
		}
	}
	for _, a := range d.Damage {
		var n int64
		for _, v := range a.Outcomes {
			n += v
		}
		if n != a.Misses {
			t.Errorf("actor %s outcomes %v sum to %d, misses %d", a.Actor, a.Outcomes, n, a.Misses)
		}
		actorMiss += a.Misses
	}
	if int64(dmg) != typeDmg || skillMiss != typeMiss || actorMiss > skillMiss || !melee {
		t.Errorf("type damage %d (want %v), misses skill %d type %d actor %d, melee row %v", typeDmg, dmg, skillMiss, typeMiss, actorMiss, melee)
	}
	if spellDmg != dmg || tl != dmg {
		t.Errorf("spell sum %v timeline sum %v, damage %v", spellDmg, tl, dmg)
	}
	if len(d.Fights) == 0 || len(d.Timeline.Actors) == 0 || len(d.Timeline.Points) != len(d.Timeline.Actors) {
		t.Errorf("fights %d timeline actors %d", len(d.Fights), len(d.Timeline.Actors))
	}
	if _, err := s.Encounter(ctx, top.LogID, -5); err != ErrNotFound {
		t.Errorf("unknown encounter: %v", err)
	}

	// Trends for the top damage dealer cover every encounter they hit in.
	actors, err := s.Actors(ctx, Filter{})
	if err != nil || len(actors) == 0 {
		t.Fatalf("actors %v %v", actors, err)
	}
	tr, err := s.Trend(ctx, Filter{}, actors[0].Name)
	if err != nil || len(tr) == 0 {
		t.Fatalf("trend %v %v", tr, err)
	}
	var trDmg int64
	for _, p := range tr {
		trDmg += p.Damage
		if p.Share < 0 || p.Share > 1 {
			t.Errorf("share %+v", p)
		}
	}
	if trDmg != actors[0].Damage {
		t.Errorf("trend damage %d, actor damage %d", trDmg, actors[0].Damage)
	}

	cov, err := s.Coverage(ctx, Filter{})
	if err != nil || cov.Lines != 3166 || cov.Unparsed == 0 || len(cov.Shapes) == 0 || len(cov.ByDate) == 0 {
		t.Fatalf("coverage lines %d unparsed %d shapes %d err %v", cov.Lines, cov.Unparsed, len(cov.Shapes), err)
	}
	if strings.ContainsAny(cov.Shapes[0].Shape, "0123456789") {
		t.Errorf("shape keeps digits: %q", cov.Shapes[0].Shape)
	}
}

func TestConsole(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	r, err := s.Console(ctx, "SELECT event_type, count(*) AS n, sum(amount) AS total FROM events GROUP BY 1 ORDER BY 2 DESC;")
	if err != nil || len(r.Rows) == 0 || r.Columns[0] != "event_type" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, ok := r.Rows[0][2].(int64); !ok && r.Rows[0][2] != nil {
		t.Errorf("hugeint sum not converted: %T", r.Rows[0][2])
	}
	if r, err := s.Console(ctx, "FROM events"); err != nil || !r.Truncated || len(r.Rows) != MaxConsoleRows {
		t.Errorf("limit: %v %v", r != nil && r.Truncated, err)
	}
	for _, bad := range []string{
		"DROP VIEW events",
		"CREATE TABLE x AS SELECT 1",
		"SELECT 1; DROP VIEW events",
		"COPY events TO 'x.csv'",
		"INSERT INTO t VALUES (1)",
		"ATTACH 'x.db'",
		"SET enable_external_access = true",
		"SELECT * FROM query('DROP VIEW events')",
		"SELECT * FROM read_text('../../go.mod')",
		"",
	} {
		if _, err := s.Console(ctx, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if ok, _ := s.DB.Has(ctx, "events"); !ok {
		t.Error("events view gone")
	}
}

// TestSectionQueries checks that the SQL behind each section runs as-is in
// the SQL console and gives the same rows as the section.
func TestSectionQueries(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	for _, f := range []Filter{{Character: "Anamorf", From: "2023-08-01"}, {Enemy: "o'"}} {
		list, err := s.Encounters(ctx, f, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if r, err := s.Console(ctx, list.SQL); err != nil || int64(len(r.Rows)) != list.Total {
			t.Fatalf("list sql: %v, want %d rows\n%s", err, list.Total, list.SQL)
		}
	}
	all, err := s.Encounters(ctx, Filter{}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The encounter with the most damage has every section filled.
	top := all.Rows[0]
	for _, r := range all.Rows {
		if r.DamageDealt > top.DamageDealt {
			top = r
		}
	}
	d, err := s.Encounter(ctx, top.LogID, top.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"fights": len(d.Fights), "damage": len(d.Damage), "taken": len(d.Taken), "healing": len(d.Healing),
		"heals_received": len(d.HealsReceived), "damage_skills": len(d.DamageSpells), "damage_types": len(d.DamageTypes),
		"heal_spells": len(d.HealSpells), "timeline": -1}
	for k, n := range want {
		q, ok := d.Queries[k]
		if !ok {
			t.Errorf("no query %s", k)
			continue
		}
		if strings.Contains(q, "$1") {
			t.Errorf("%s keeps a placeholder", k)
		}
		r, err := s.Console(ctx, q)
		if err != nil {
			t.Errorf("%s: %v\n%s", k, err, q)
			continue
		}
		if n >= 0 && len(r.Rows) != n {
			t.Errorf("%s: %d rows, section has %d", k, len(r.Rows), n)
		}
	}
	if r, _ := s.Console(ctx, d.Queries["damage"]); len(d.Damage) > 0 && toInt(r.Rows[0][2]) != d.Damage[0].Total {
		t.Errorf("damage total %v, section %d", r.Rows[0], d.Damage[0].Total)
	}

	cov, err := s.Coverage(ctx, Filter{From: "2023-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	for k, n := range map[string]int{"by_type": len(cov.ByType), "by_date": len(cov.ByDate), "shapes": len(cov.Shapes)} {
		r, err := s.Console(ctx, cov.Queries[k])
		if err != nil || len(r.Rows) != n {
			t.Errorf("coverage %s: %v rows %d want %d\n%s", k, err, len(r.Rows), n, cov.Queries[k])
		}
	}
}

func TestSQLText(t *testing.T) {
	got := SQLText("SELECT $1, $2, $10, $3", "it's", int64(4), nil, 5, 6, 7, 8, 9, 10, true)
	if want := "SELECT 'it''s', 4, TRUE, NULL"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
}
