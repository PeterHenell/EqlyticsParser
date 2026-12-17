package enrich

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/model"
	"github.com/PeterHenell/EqlyticsParser/internal/parser"
)

type recSink struct {
	events     []model.Event
	starts     []Combat
	ends       []Combat
	encounters []Encounter
}

func (s *recSink) Event(e *model.Event) error  { s.events = append(s.events, *e); return nil }
func (s *recSink) CombatStart(c *Combat) error { s.starts = append(s.starts, *c); return nil }
func (s *recSink) CombatEnd(c *Combat) error   { s.ends = append(s.ends, *c); return nil }
func (s *recSink) EncounterEnd(e *Encounter) error {
	s.encounters = append(s.encounters, *e)
	return nil
}

var t0 = time.Date(2023, 8, 15, 21, 0, 0, 0, time.UTC)

// run feeds "<seconds> <body>" lines through a fresh enricher.
func run(t *testing.T, roster []Player, script string) *recSink {
	t.Helper()
	return runWith(t, parser.Live, roster, script)
}

func runWith(t *testing.T, p *parser.Parser, roster []Player, script string) *recSink {
	t.Helper()
	s := &recSink{}
	en := New(Config{LogID: "L", Character: "Anamorf", Server: "aradune", Roster: roster, CritAfterHit: p.CritAfterHit}, s)
	n := int64(0)
	for _, l := range strings.Split(strings.TrimSpace(script), "\n") {
		var sec int
		var body string
		l = strings.TrimSpace(l)
		if _, err := fmt.Sscanf(l, "%d", &sec); err != nil {
			t.Fatalf("bad script line %q", l)
		}
		body = strings.TrimSpace(l[strings.Index(l, " "):])
		n++
		ev := p.Parse(t0.Add(time.Duration(sec)*time.Second), body)
		ev.LineNo = n
		if err := en.Process(&ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := en.Close(); err != nil {
		t.Fatal(err)
	}
	return s
}

var raid = []Player{{Name: "Kolovrat", Source: "roster"}, {Name: "Bonerol", Source: "roster"}}

func TestSelfPetsAndPlayers(t *testing.T) {
	s := run(t, raid, `
0 You hit a vault sentry for 100 points of fire damage by Spark.
0 Anamorf`+"`"+`s pet bites A vault sentry for 20 points of damage.
0 Kolovrat healed you for 50 (80) hit points by Light.
`)
	e := s.events[0]
	if e.Source != "Anamorf" || !e.SourceIsSelf || !e.SourceIsPlayer || e.SourceOwner != "Anamorf" {
		t.Errorf("self not resolved: %+v", e)
	}
	p := s.events[1]
	if p.SourceOwner != "Anamorf" || p.SourceIsPlayer || p.Target != "a vault sentry" {
		t.Errorf("pet: %+v", p)
	}
	h := s.events[2]
	if h.Target != "Anamorf" || !h.TargetIsSelf || !h.SourceIsPlayer || h.Overheal != 30 {
		t.Errorf("heal: %+v", h)
	}
	if e.LogID != "L" || e.Character != "Anamorf" || e.Server != "aradune" || e.LineNo != 1 {
		t.Errorf("identity: %+v", e)
	}
}

func TestGapBoundary(t *testing.T) {
	// 15 s without damage keeps the fight; 16 s ends it.
	s := run(t, raid, `
0  Kolovrat slashes a rat for 10 points of damage.
15 Kolovrat slashes a rat for 10 points of damage.
31 Kolovrat slashes a rat for 10 points of damage.
`)
	if len(s.ends) != 2 {
		t.Fatalf("fights = %d, want 2: %+v", len(s.ends), s.ends)
	}
	a, b := s.ends[0], s.ends[1]
	if a.CombatID != 1 || a.DamageDealt != 20 || a.DurationS != 16 || a.EndReason != "gap" {
		t.Errorf("first fight %+v", a)
	}
	if b.CombatID != 3 || b.EndReason != "eof" || len(s.encounters) != 2 {
		t.Errorf("second fight %+v, encounters %d", b, len(s.encounters))
	}
	if s.events[2].CombatID != 3 {
		t.Errorf("event 3 combat id %d", s.events[2].CombatID)
	}
}

func TestOverlappingFightsOneEncounter(t *testing.T) {
	s := run(t, raid, `
0  Kolovrat slashes a rat for 10 points of damage.
5  A snake bites Bonerol for 7 points of damage.
6  Bonerol healed Bonerol for 7 hit points by Heal.
10 Kolovrat slashes a rat for 30 points of damage.
11 a rat has been slain by Kolovrat!
20 Bonerol hits a snake for 5 points of damage.
40 Bonerol hits a snake for 5 points of damage.
`)
	if len(s.ends) != 3 {
		t.Fatalf("fights = %+v", s.ends)
	}
	rat, snake := s.ends[0], s.ends[1]
	if rat.Enemy != "a rat" || !rat.Killed || rat.EndReason != "slain" || rat.DamageDealt != 40 {
		t.Errorf("rat %+v", rat)
	}
	if snake.Enemy != "a snake" || snake.DamageTaken != 7 || snake.DamageDealt != 5 || snake.EndReason != "gap" {
		t.Errorf("snake %+v", snake)
	}
	enc := s.encounters[0]
	if enc.EncounterID != 1 || len(enc.CombatIDs) != 2 || enc.PrimaryEnemy != "a rat" || enc.Kills != 1 || enc.Healing != 7 {
		t.Errorf("encounter %+v", enc)
	}
	// The heal during the encounter carries its id but no combat id.
	if h := s.events[2]; h.EncounterID != 1 || h.CombatID != 0 {
		t.Errorf("heal ids %+v", h)
	}
}

func TestHealsAndMissesDoNotStartFights(t *testing.T) {
	s := run(t, raid, `
0 Bonerol healed Kolovrat for 7 hit points by Heal.
1 a rat tries to bite Kolovrat, but misses!
`)
	if len(s.starts) != 0 {
		t.Errorf("fights started: %+v", s.starts)
	}
}

func TestDoTOnlyFightAndUnattributedDamage(t *testing.T) {
	s := run(t, raid, `
0 a rat has taken 100 damage from Pyre by Kolovrat.
3 Kolovrat has taken 50 damage by Poison Cloud.
6 a rat has taken 100 damage from your Venom.
`)
	if len(s.ends) != 1 || s.ends[0].Enemy != "a rat" || s.ends[0].DamageDealt != 200 {
		t.Errorf("fights %+v", s.ends)
	}
	if got := s.ends[0].Participants; strings.Join(got, ",") != "Anamorf,Kolovrat" {
		t.Errorf("participants %v", got)
	}
}

// Damage on a friendly with no attacker named joins the latest active fight
// as damage taken; with no fight going it starts none.
func TestSourcelessDamageTakenJoinsLatestFight(t *testing.T) {
	s := runWith(t, parser.RatquestEmu, raid, `
0 Lava sears your skin.  You have taken 5 points of damage.
10 You crush a rat for 100 points of damage.
11 A rat hits YOU for 20 points of damage.
12 You crush a snake for 100 points of damage.
13 Lava sears your skin.  You have taken 300 points of damage.
14 a rat was hit by non-melee for 11 points of damage.
`)
	if len(s.starts) != 2 {
		t.Fatalf("fights %+v", s.starts)
	}
	got := map[string]Combat{}
	for _, c := range s.ends {
		got[c.Enemy] = c
	}
	if c := got["a rat"]; c.DamageTaken != 20 || c.DamageDealt != 111 {
		t.Errorf("rat %+v", c)
	}
	if c := got["a snake"]; c.DamageTaken != 300 {
		t.Errorf("snake %+v", c)
	}
	if s.events[0].CombatID != 0 {
		t.Errorf("damage before any fight joined one: %+v", s.events[0])
	}
}

func TestLearnerSpreadsThroughHeals(t *testing.T) {
	l := NewLearner("Anamorf", nil)
	for _, body := range []string{
		"Zed healed Yan for 5 hit points by Heal.",      // seen before Yan is known
		"You healed Yan for 5 hit points by Heal.",      // Yan via self
		"a bat healed itself for 5 hit points by Tap.",  // teaches nothing
		"Gnoll Shaman healed a gnoll for 5 hit points.", // NPCs stay out
		"Rex tells the guild, 'hi'",
		"Qor`s pet healed Anamorf for 5 hit points by Mend.",
		// A boss "healed" by a damage spell stays hostile.
		"Thornbustle hits Yan for 5 points of damage.",
		"Thornbustle hits Rex for 5 points of damage.",
		"Rex hits Thornbustle for 5 points of damage.",
		"Yan healed Thornbustle for 900 hit points by Frozen Venin.",
	} {
		ev := parser.Parse(t0, body)
		l.Observe(&ev)
	}
	got := map[string]string{}
	for _, p := range l.Players() {
		got[p.Name] = p.Source
	}
	for _, n := range []string{"Anamorf", "Yan", "Zed", "Rex", "Qor"} {
		if got[n] == "" {
			t.Errorf("%s not learned: %v", n, got)
		}
	}
	if len(got) != 5 {
		t.Errorf("players %v", got)
	}
}

func TestReadRoster(t *testing.T) {
	guild := "Aammer\t85\tCleric\tRaider\t\t03/31/23\n" +
		"1\tStroma\t125\tMagician\tGroup Leader\t\t\tYes\n" +
		"not a player line\n"
	ps, err := ReadRoster(strings.NewReader(guild))
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0].Name != "Aammer" || ps[0].Class != "Cleric" || ps[1].Name != "Stroma" || ps[1].Level != 125 {
		t.Errorf("roster %+v", ps)
	}
}

func TestPetOwnerAndCanonical(t *testing.T) {
	for in, want := range map[string]string{
		"Stormfur`s pet": "Stormfur", "Wurzl`s ward": "Wurzl", "Khalshazar`s Mount": "Khalshazar",
		"Sveis`s familiar": "Sveis", "Kodiakbrujah`s warder": "Kodiakbrujah", "Stormfur": "",
	} {
		if got := PetOwner(in); got != want {
			t.Errorf("PetOwner(%q) = %q", in, got)
		}
	}
	if canonical("An enchanted unicorn") != "an enchanted unicorn" || canonical("The Sandman") != "The Sandman" {
		t.Error("canonical")
	}
}

// Ratquest logs caster-less heals without a spell; the ones right after
// your own melee hit are melee lifetap and count as your healing.
func TestRatquestUnnamedHeals(t *testing.T) {
	s := runWith(t, parser.RatquestEmu, nil, `
0 You slash an imperial guard for 1717 points of damage.
0 You have been healed for 858 points of damage.
1 Anamorf has healed herself for 506 points of damage. (Strike of the Chosen)
3 You have been healed for 11 points of damage.
`)
	want := []string{"", model.MeleeLifetap, "Strike of the Chosen", model.UnnamedHeal}
	for i, w := range want {
		if s.events[i].Spell != w {
			t.Errorf("event %d spell %q, want %q", i, s.events[i].Spell, w)
		}
	}
	for _, i := range []int{1, 3} {
		if e := s.events[i]; e.Source != "Anamorf" || e.SourceOwner != "Anamorf" || !e.SourceIsSelf || !e.SourceIsPlayer {
			t.Errorf("unnamed heal %d not credited to self: %+v", i, e)
		}
	}
}

// "You perform an exceptional heal! (N)" makes the next heal by the same
// healer in that second a crit, with N as its full size.
func TestRatquestCritHeals(t *testing.T) {
	s := runWith(t, parser.RatquestEmu, nil, `
0 You perform an exceptional heal! (622)
0 Anamorf has healed herself for 622 points of damage. (Strike of the Chosen)
1 You perform an exceptional heal! (1244)
1 Anamorf has healed herself for 300 points of damage. (Strike of the Chosen)
2 You perform an exceptional heal! (622)
2 You have been healed for 100 points of damage.
3 Anamorf has healed herself for 311 points of damage. (Strike of the Chosen)
`)
	type want struct {
		crit               bool
		intended, overheal int64
	}
	for i, w := range map[int]want{1: {true, 622, 0}, 3: {true, 1244, 944}, 5: {false, 100, 0}, 6: {false, 311, 0}} {
		e := s.events[i]
		if contains(e.Modifiers, "Critical") != w.crit || e.Intended != w.intended || e.Overheal != w.overheal {
			t.Errorf("event %d: %+v, want %+v", i, e, w)
		}
	}
	if s.events[0].Type != model.Crit || s.events[0].Source != "Anamorf" {
		t.Errorf("crit line: %+v", s.events[0])
	}
}

// Ratquest logs a melee crit after the hit, sometimes with the lifetap heal
// in between; the hit gets marked and order is kept.
func TestRatquestMeleeCrits(t *testing.T) {
	s := runWith(t, parser.RatquestEmu, nil, `
0 You crush a dracoliche for 700 points of damage.
0 Anamorf scores a critical hit! (700)
1 You crush a dracoliche for 18067 points of damage.
1 You have been healed for 8194 points of damage.
1 Anamorf lands a Crippling Blow!(18067)
2 You crush a dracoliche for 300 points of damage.
2 Anamorf scores a critical hit! (999)
3 You crush a dracoliche for 5 points of damage.
`)
	var hits [][]string
	for i, e := range s.events {
		if e.Type == model.Melee {
			hits = append(hits, e.Modifiers)
		}
		if i > 0 && e.LineNo < s.events[i-1].LineNo {
			t.Errorf("out of order: line %d after %d", e.LineNo, s.events[i-1].LineNo)
		}
	}
	want := [][]string{{"Critical"}, {"Critical", "Crippling Blow"}, nil, nil}
	if fmt.Sprint(hits) != fmt.Sprint(want) {
		t.Errorf("melee modifiers %v, want %v", hits, want)
	}
	if len(s.events) != 8 {
		t.Errorf("%d events, want 8 (last hit flushed on close)", len(s.events))
	}
}

// "You deliver a critical blast! (N) (Spell)" marks the caster's next
// damage with that spell in the same second, also when partly absorbed.
func TestRatquestSpellCrits(t *testing.T) {
	s := runWith(t, parser.RatquestEmu, nil, `
0 You deliver a critical blast! (622) (Strike of the Chosen)
0 Anamorf has healed herself for 622 points of damage. (Strike of the Chosen)
0 Anamorf hit a dracoliche for 622 points of non-melee damage. (Strike of the Chosen)
1 You deliver a critical blast! (1006) (Scream of Death Strike)
1 Anamorf hit a dracoliche for 311 points of non-melee damage. (Strike of the Chosen)
1 Anamorf hit a dracoliche for 705 points of non-melee damage. (Scream of Death Strike)
2 You deliver a critical blast! (622) (Strike of the Chosen)
3 Anamorf hit a dracoliche for 311 points of non-melee damage. (Strike of the Chosen)
`)
	var crits []bool
	for _, e := range s.events {
		if e.Type == model.SpellDamage {
			crits = append(crits, contains(e.Modifiers, "Critical"))
		}
	}
	if fmt.Sprint(crits) != "[true false true false]" {
		t.Errorf("spell damage crits %v, want [true false true false]", crits)
	}
	if contains(s.events[1].Modifiers, "Critical") {
		t.Errorf("the heal was marked by the blast: %+v", s.events[1])
	}
}
