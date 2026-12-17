// Package analytics answers the Analytics view's questions with predefined,
// parameterised DuckDB queries over the Parquet data folder. The browser
// never sends SQL to these endpoints; the separate SQL console (Console)
// accepts a single read-only SELECT.
package analytics

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/metrics"
	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// Service runs the analytics queries.
type Service struct {
	DB *duck.DB
}

// Filter narrows encounters. Empty fields match everything; dates are
// YYYY-MM-DD in log (game) time and inclusive.
type Filter struct {
	Character   string `json:"character"`
	Server      string `json:"server"`
	From        string `json:"from"`
	To          string `json:"to"`
	Enemy       string `json:"enemy"`
	MinDuration int64  `json:"min_duration"`
}

// notReplaced keeps encounters (alias en) that no copy was made from:
// renamed and merged encounters show as their copy instead.
const notReplaced = `(en.log_id || ':' || en.encounter_id::VARCHAR) NOT IN (SELECT unnest(sources) FROM encounters)`

// where returns the encounter filter for alias en, using $1..$6. The enemy
// text also matches the names given to copies.
func (f Filter) where() (string, []any) {
	return `(($1 = '' OR en.character = $1) AND ($2 = '' OR en.server = $2)
  AND en.start_ts::DATE >= coalesce(try_cast($3 AS DATE), DATE '0001-01-01')
  AND en.start_ts::DATE <= coalesce(try_cast($4 AS DATE), DATE '9999-12-31')
  AND ($5 = '' OR len(list_filter(en.enemies, lambda x: contains(lower(x), lower($5)))) > 0
    OR contains(lower(coalesce(en.name, '')), lower($5)))
  AND en.duration_s >= $6
  AND ` + notReplaced + `)`, []any{f.Character, f.Server, f.From, f.To, f.Enemy, f.MinDuration}
}

func (s *Service) query(ctx context.Context, q string, args ...any) (rows, error) {
	r, err := s.DB.Query(ctx, q, args...)
	if err != nil {
		return rows{}, err
	}
	return wrap(r), nil
}

// ready reports whether the datasets needed have any data yet.
func (s *Service) ready(ctx context.Context, ds ...string) (bool, error) {
	return s.DB.Has(ctx, ds...)
}

// --- overview ---

// CharacterSummary is one character's data in the folder.
type CharacterSummary struct {
	Character  string    `json:"character"`
	Server     string    `json:"server"`
	First      time.Time `json:"first"`
	Last       time.Time `json:"last"`
	Encounters int64     `json:"encounters"`
	Seconds    int64     `json:"seconds"`
	Damage     int64     `json:"damage"`
}

// Overview lists the characters with data.
func (s *Service) Overview(ctx context.Context) ([]CharacterSummary, error) {
	out := []CharacterSummary{}
	if ok, err := s.ready(ctx, parquet.Encounters); !ok || err != nil {
		return out, err
	}
	r, err := s.query(ctx, `SELECT character, server, min(start_ts) AS first, max(start_ts) AS last,
  count(*) AS n, sum(duration_s)::BIGINT AS secs, sum(damage_dealt)::BIGINT AS dmg
FROM encounters en WHERE `+notReplaced+` GROUP BY ALL ORDER BY last DESC`)
	if err != nil {
		return nil, err
	}
	for i := range r.Rows {
		out = append(out, CharacterSummary{Character: r.str(i, "character"), Server: r.str(i, "server"),
			First: r.ts(i, "first"), Last: r.ts(i, "last"), Encounters: r.i64(i, "n"), Seconds: r.i64(i, "secs"), Damage: r.i64(i, "dmg")})
	}
	return out, nil
}

// --- encounter list ---

// EncounterRow is one encounter in the list.
type EncounterRow struct {
	LogID        string    `json:"log_id"`
	ID           int64     `json:"id"`
	Character    string    `json:"character"`
	Server       string    `json:"server"`
	Start        time.Time `json:"start"`
	DurationS    int64     `json:"duration_s"`
	PrimaryEnemy string    `json:"primary_enemy"`
	// Name is the name the user gave a copy (renamed or merged encounters).
	Name string `json:"name,omitempty"`
	// IsCopy marks a renamed or merged encounter; Sources are the
	// "log_id:id" of the encounters it was copied from.
	IsCopy      bool     `json:"is_copy,omitempty"`
	Sources     []string `json:"sources,omitempty"`
	Enemies     int64    `json:"enemies"`
	DamageDealt int64    `json:"damage_dealt"`
	DamageTaken int64    `json:"damage_taken"`
	Healing     int64    `json:"healing"`
	Overheal    int64    `json:"overheal"`
	Kills       int64    `json:"kills"`
	DPS         float64  `json:"dps"`
}

// EncounterList is a page of encounters, newest first.
type EncounterList struct {
	Total int64          `json:"total"`
	Rows  []EncounterRow `json:"rows"`
	SQL   string         `json:"sql"` // the list's query, for the SQL tab
}

// MaxListRows caps one page of the encounter list.
const MaxListRows = 5000

// Encounters lists encounters matching f, newest first.
func (s *Service) Encounters(ctx context.Context, f Filter, limit, offset int) (*EncounterList, error) {
	out := &EncounterList{Rows: []EncounterRow{}}
	if ok, err := s.ready(ctx, parquet.Encounters); !ok || err != nil {
		return out, err
	}
	if limit <= 0 || limit > MaxListRows {
		limit = MaxListRows
	}
	w, args := f.where()
	q := `SELECT en.log_id, en.encounter_id, en.character, en.server, en.start_ts, en.duration_s,
  en.primary_enemy, en.name, en.sources, len(en.enemies) AS n_enemies, en.damage_dealt, en.damage_taken, en.healing, en.overheal, en.kills,
  count(*) OVER () AS total
FROM encounters en WHERE ` + w + `
ORDER BY en.start_ts DESC, en.encounter_id DESC LIMIT ` + fmt.Sprint(limit) + ` OFFSET ` + fmt.Sprint(max(offset, 0))
	out.SQL = SQLText(q, args...)
	r, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	for i := range r.Rows {
		e := EncounterRow{LogID: r.str(i, "log_id"), ID: r.i64(i, "encounter_id"), Character: r.str(i, "character"),
			Server: r.str(i, "server"), Start: r.ts(i, "start_ts"), DurationS: r.i64(i, "duration_s"),
			PrimaryEnemy: r.str(i, "primary_enemy"), Enemies: r.i64(i, "n_enemies"), DamageDealt: r.i64(i, "damage_dealt"),
			DamageTaken: r.i64(i, "damage_taken"), Healing: r.i64(i, "healing"), Overheal: r.i64(i, "overheal"), Kills: r.i64(i, "kills")}
		e.DPS = metrics.Rate(e.DamageDealt, e.DurationS)
		e.setCopy(r, i)
		out.Total = r.i64(i, "total")
		out.Rows = append(out.Rows, e)
	}
	return out, nil
}

// --- encounter detail ---

// Fight is one enemy fight in an encounter.
type Fight struct {
	ID          int64     `json:"id"`
	Enemy       string    `json:"enemy"`
	Start       time.Time `json:"start"`
	DurationS   int64     `json:"duration_s"`
	DamageDealt int64     `json:"damage_dealt"`
	DamageTaken int64     `json:"damage_taken"`
	Killed      bool      `json:"killed"`
}

// ActorDamage is damage done or taken by one actor.
type ActorDamage struct {
	Actor    string  `json:"actor"`
	IsPlayer bool    `json:"is_player"`
	Total    int64   `json:"total"`
	Rate     float64 `json:"rate"`
	Hits     int64   `json:"hits"`
	Crits    int64   `json:"crits"`
	Misses   int64   `json:"misses"`
	MaxHit   int64   `json:"max_hit"`
	// Set for damage done: misses by outcome (see MissOutcomes) and the
	// damage of critical hits.
	Outcomes  map[string]int64 `json:"outcomes,omitempty"`
	CritTotal int64            `json:"crit_total,omitempty"`
}

// ActorHealing is healing done (or received) by one actor.
type ActorHealing struct {
	Actor     string  `json:"actor"`
	IsPlayer  bool    `json:"is_player"`
	Effective int64   `json:"effective"`
	Overheal  int64   `json:"overheal"`
	Rate      float64 `json:"rate"`
	Casts     int64   `json:"casts"`
}

// SpellRow is one actor's damage or healing with one spell or skill.
// Type, Misses, Min and CritTotal are set for damage only.
type SpellRow struct {
	Actor     string `json:"actor"`
	Spell     string `json:"spell"`
	Type      string `json:"type,omitempty"`
	Total     int64  `json:"total"`
	Overheal  int64  `json:"overheal,omitempty"`
	Count     int64  `json:"count"`
	Crits     int64  `json:"crits"`
	CritTotal int64  `json:"crit_total,omitempty"`
	Misses    int64  `json:"misses"`
	Max       int64  `json:"max"`
	Min       int64  `json:"min,omitempty"`
}

// Timeline is damage (top actors and raid), healing and damage taken per
// bucket of Step seconds from Start.
type Timeline struct {
	Start   time.Time   `json:"start"`
	Step    int64       `json:"step_s"`
	Raid    []float64   `json:"raid"`
	Healing []float64   `json:"healing"`
	Taken   []float64   `json:"taken"`
	Actors  []string    `json:"actors"`
	Points  [][]float64 `json:"points"`
}

// EncounterDetail is everything the encounter page shows.
type EncounterDetail struct {
	Encounter     EncounterRow    `json:"encounter"`
	Fights        []Fight         `json:"fights"`
	Damage        []ActorDamage   `json:"damage"`
	Taken         []ActorDamage   `json:"taken"`
	Healing       []ActorHealing  `json:"healing"`
	HealsReceived []ActorHealing  `json:"heals_received"`
	DamageSpells  []SpellRow      `json:"damage_spells"`
	DamageTypes   []DamageTypeRow `json:"damage_types"`
	HealSpells    []SpellRow      `json:"heal_spells"`
	Timeline      *Timeline       `json:"timeline"`
	// Queries holds, per section, the SQL behind it with this encounter's
	// values filled in, for the SQL tab. Keys: fights, damage, taken,
	// healing, heals_received, damage_skills, damage_types, heal_spells,
	// timeline.
	Queries map[string]string `json:"queries"`
}

// ErrNotFound is returned for an unknown encounter.
var ErrNotFound = fmt.Errorf("encounter not found")

// The metric definitions of internal/metrics, as join + filter fragments
// over events e joined to combats c.
const (
	fightJoin = `FROM events e JOIN combats c ON c.log_id = e.log_id AND c.combat_id = e.combat_id
WHERE e.log_id = $1 AND e.encounter_id = $2`
	damageTypes   = `('melee','spell_damage','proc','damage_shield','dot')`
	isDamageDone  = `e.event_type IN ` + damageTypes + ` AND e.target = c.enemy`
	isDamageTaken = `e.event_type IN ` + damageTypes + ` AND (e.source = c.enemy OR coalesce(e.source, '') = '') AND e.target <> c.enemy`
	isCrit        = `list_contains(e.modifiers, 'Critical')`
	// skill names melee and damage shields, which have no spell.
	skill = `coalesce(e.spell, CASE e.event_type WHEN 'melee' THEN 'Melee: ' || coalesce(e.verb, '') WHEN 'damage_shield' THEN 'Damage shield' ELSE e.event_type END)`
)

// Encounter returns the detail of one encounter.
func (s *Service) Encounter(ctx context.Context, logID string, id int64) (*EncounterDetail, error) {
	if ok, err := s.ready(ctx, parquet.Encounters, parquet.Events, parquet.Combats); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotFound
	}
	r, err := s.query(ctx, `SELECT log_id, encounter_id, character, server, start_ts, end_ts, duration_s, primary_enemy,
  name, sources, len(enemies) AS n_enemies, damage_dealt, damage_taken, healing, overheal, kills
FROM encounters WHERE log_id = $1 AND encounter_id = $2 LIMIT 1`, logID, id)
	if err != nil {
		return nil, err
	}
	if len(r.Rows) == 0 {
		return nil, ErrNotFound
	}
	d := &EncounterDetail{Encounter: EncounterRow{LogID: logID, ID: id, Character: r.str(0, "character"), Server: r.str(0, "server"),
		Start: r.ts(0, "start_ts"), DurationS: r.i64(0, "duration_s"), PrimaryEnemy: r.str(0, "primary_enemy"),
		Enemies: r.i64(0, "n_enemies"), DamageDealt: r.i64(0, "damage_dealt"), DamageTaken: r.i64(0, "damage_taken"),
		Healing: r.i64(0, "healing"), Overheal: r.i64(0, "overheal"), Kills: r.i64(0, "kills")}}
	dur := d.Encounter.DurationS
	d.Encounter.DPS = metrics.Rate(d.Encounter.DamageDealt, dur)
	d.Encounter.setCopy(r, 0)
	// A merged encounter's parts can have gaps between them: its timeline
	// spans first start to last end, while rates use the summed durations.
	span := dur
	if end := r.ts(0, "end_ts"); !end.IsZero() {
		span = max(span, int64(math.Ceil(end.Sub(d.Encounter.Start).Seconds())))
	}

	d.Queries = map[string]string{}
	record := func(key, q string) string {
		d.Queries[key] = SQLText(q, logID, id, d.Encounter.Start)
		return q
	}

	if r, err = s.query(ctx, record("fights", `SELECT combat_id, enemy, start_ts, duration_s, damage_dealt, damage_taken, killed
FROM combats WHERE log_id = $1 AND encounter_id = $2 ORDER BY start_ts, combat_id`), logID, id); err != nil {
		return nil, err
	}
	d.Fights = []Fight{}
	for i := range r.Rows {
		d.Fights = append(d.Fights, Fight{ID: r.i64(i, "combat_id"), Enemy: r.str(i, "enemy"), Start: r.ts(i, "start_ts"),
			DurationS: r.i64(i, "duration_s"), DamageDealt: r.i64(i, "damage_dealt"), DamageTaken: r.i64(i, "damage_taken"), Killed: r.boolean(i, "killed")})
	}

	// Damage done, with misses against the enemies of the fight.
	if d.Damage, err = s.actorDamage(ctx, record("damage", actorDamageSQL(`coalesce(e.source_owner, '')`,
		`bool_or(e.source_is_player OR e.source <> e.source_owner)`, isDamageDone, `e.event_type = 'miss' AND e.target = c.enemy`)), logID, id, dur); err != nil {
		return nil, err
	}
	if d.Taken, err = s.actorDamage(ctx, record("taken", actorDamageSQL(`coalesce(e.target, '')`, `bool_or(e.target_is_player)`, isDamageTaken,
		`e.event_type = 'miss' AND e.source = c.enemy AND e.target <> c.enemy`)), logID, id, dur); err != nil {
		return nil, err
	}
	if d.Healing, err = s.actorHealing(ctx, record("healing", actorHealingSQL(`coalesce(e.source_owner, '')`, `bool_or(e.source_is_player)`)), logID, id, dur); err != nil {
		return nil, err
	}
	if d.HealsReceived, err = s.actorHealing(ctx, record("heals_received", actorHealingSQL(`coalesce(e.target, '')`, `bool_or(e.target_is_player)`)), logID, id, dur); err != nil {
		return nil, err
	}
	// Hits, misses and crits per skill and damage type. Misses here also
	// count resisted spells, so they replace the melee-only actor misses.
	var outcomes map[string]map[string]int64
	record("damage_types", damageTypesSQL)
	if d.DamageSpells, d.DamageTypes, outcomes, err = s.damageSkills(ctx, record("damage_skills", damageSkillsSQL), logID, id); err != nil {
		return nil, err
	}
	for i := range d.Damage {
		a := &d.Damage[i]
		a.Outcomes, a.Misses = outcomes[a.Actor], 0
		for _, n := range a.Outcomes {
			a.Misses += n
		}
		for _, sp := range d.DamageSpells {
			if sp.Actor == a.Actor {
				a.CritTotal += sp.CritTotal
			}
		}
	}
	if d.HealSpells, err = s.spells(ctx, record("heal_spells", `SELECT coalesce(e.source_owner, '') AS actor, coalesce(e.spell, '') AS spell,
  sum(e.amount)::BIGINT AS total, sum(e.overheal)::BIGINT AS overheal, count(*) AS n, count(*) FILTER (`+isCrit+`) AS crits, max(e.amount) AS mx
FROM events e WHERE e.log_id = $1 AND e.encounter_id = $2 AND e.event_type IN ('heal','hot')
GROUP BY ALL ORDER BY total DESC LIMIT 300`), logID, id); err != nil {
		return nil, err
	}
	if d.Timeline, err = s.timeline(ctx, d, span, record, logID, id); err != nil {
		return nil, err
	}
	return d, nil
}

// actorDamageSQL sums damage per actor (an expression over e) for hits
// matching cond, with misses matching missCond.
func actorDamageSQL(actor, isPlayer, cond, missCond string) string {
	return `WITH hits AS (
  SELECT ` + actor + ` AS actor, ` + isPlayer + ` AS is_player, sum(e.amount)::BIGINT AS total, count(*) AS hits,
    count(*) FILTER (` + isCrit + `) AS crits, max(e.amount) AS max_hit
  ` + fightJoin + ` AND ` + cond + ` GROUP BY 1),
misses AS (
  SELECT ` + actor + ` AS actor, count(*) AS misses ` + fightJoin + ` AND ` + missCond + ` GROUP BY 1)
SELECT h.*, coalesce(m.misses, 0) AS misses FROM hits h LEFT JOIN misses m USING (actor)
ORDER BY total DESC, actor`
}

func (s *Service) actorDamage(ctx context.Context, q, logID string, id, dur int64) ([]ActorDamage, error) {
	r, err := s.query(ctx, q, logID, id)
	if err != nil {
		return nil, err
	}
	out := []ActorDamage{}
	for i := range r.Rows {
		a := ActorDamage{Actor: r.str(i, "actor"), IsPlayer: r.boolean(i, "is_player"), Total: r.i64(i, "total"),
			Hits: r.i64(i, "hits"), Crits: r.i64(i, "crits"), Misses: r.i64(i, "misses"), MaxHit: r.i64(i, "max_hit")}
		a.Rate = metrics.Rate(a.Total, dur)
		out = append(out, a)
	}
	return out, nil
}

// actorHealingSQL sums healing per actor (an expression over e).
func actorHealingSQL(actor, isPlayer string) string {
	return `SELECT ` + actor + ` AS actor, ` + isPlayer + ` AS is_player, sum(e.amount)::BIGINT AS effective,
  sum(e.overheal)::BIGINT AS overheal, count(*) AS casts
FROM events e WHERE e.log_id = $1 AND e.encounter_id = $2 AND e.event_type IN ('heal','hot')
GROUP BY 1 ORDER BY effective DESC, actor`
}

func (s *Service) actorHealing(ctx context.Context, q, logID string, id, dur int64) ([]ActorHealing, error) {
	r, err := s.query(ctx, q, logID, id)
	if err != nil {
		return nil, err
	}
	out := []ActorHealing{}
	for i := range r.Rows {
		h := ActorHealing{Actor: r.str(i, "actor"), IsPlayer: r.boolean(i, "is_player"), Effective: r.i64(i, "effective"),
			Overheal: r.i64(i, "overheal"), Casts: r.i64(i, "casts")}
		h.Rate = metrics.Rate(h.Effective, dur)
		out = append(out, h)
	}
	return out, nil
}

func (s *Service) spells(ctx context.Context, q, logID string, id int64) ([]SpellRow, error) {
	r, err := s.query(ctx, q, logID, id)
	if err != nil {
		return nil, err
	}
	out := []SpellRow{}
	for i := range r.Rows {
		out = append(out, SpellRow{Actor: r.str(i, "actor"), Spell: r.str(i, "spell"), Total: r.i64(i, "total"),
			Overheal: r.i64(i, "overheal"), Count: r.i64(i, "n"), Crits: r.i64(i, "crits"), Max: r.i64(i, "mx")})
	}
	return out, nil
}

// Timeline limits.
const (
	maxTimelineActors = 8
	maxTimelinePoints = 300
)

func (s *Service) timeline(ctx context.Context, d *EncounterDetail, span int64, record func(key, q string) string, logID string, id int64) (*Timeline, error) {
	dur := max(span, 1)
	step := max((dur+maxTimelinePoints-1)/maxTimelinePoints, 1)
	n := (dur + step - 1) / step
	t := &Timeline{Start: d.Encounter.Start, Step: step, Raid: make([]float64, n), Healing: make([]float64, n), Taken: make([]float64, n), Actors: []string{}, Points: [][]float64{}}
	idx := map[string]int{}
	for i := 0; i < len(d.Damage) && i < maxTimelineActors; i++ {
		idx[d.Damage[i].Actor] = i
		t.Actors = append(t.Actors, d.Damage[i].Actor)
		t.Points = append(t.Points, make([]float64, n))
	}
	bucket := `((epoch(e.ts) - epoch($3::TIMESTAMP)) // ` + fmt.Sprint(step) + `)::BIGINT AS b`
	start := d.Encounter.Start
	r, err := s.query(ctx, record("timeline", `SELECT `+bucket+`, CASE
    WHEN `+isDamageDone+` THEN 'd' WHEN `+isDamageTaken+` THEN 't' END AS kind,
  coalesce(e.source_owner, '') AS actor, sum(e.amount)::BIGINT AS total
`+fightJoin+` AND ((`+isDamageDone+`) OR (`+isDamageTaken+`)) GROUP BY ALL
UNION ALL
SELECT `+bucket+`, 'h', '', sum(e.amount)::BIGINT FROM events e
WHERE e.log_id = $1 AND e.encounter_id = $2 AND e.event_type IN ('heal','hot') GROUP BY ALL
ORDER BY b, kind, actor`), logID, id, start)
	if err != nil {
		return nil, err
	}
	for i := range r.Rows {
		b := r.i64(i, "b")
		if b < 0 || b >= n {
			continue
		}
		v := float64(r.i64(i, "total")) / float64(step)
		switch r.str(i, "kind") {
		case "d":
			t.Raid[b] += v
			if j, ok := idx[r.str(i, "actor")]; ok {
				t.Points[j][b] += v
			}
		case "t":
			t.Taken[b] += v
		case "h":
			t.Healing[b] += v
		}
	}
	return t, nil
}

// --- trends ---

// Actor is a player with data, for the trends picker.
type Actor struct {
	Name    string `json:"name"`
	Damage  int64  `json:"damage"`
	Healing int64  `json:"healing"`
	Fights  int64  `json:"encounters"`
}

// Actors lists players with damage or healing in the filtered encounters.
func (s *Service) Actors(ctx context.Context, f Filter) ([]Actor, error) {
	out := []Actor{}
	if ok, err := s.ready(ctx, parquet.Encounters, parquet.Events, parquet.Combats); !ok || err != nil {
		return out, err
	}
	w, args := f.where()
	r, err := s.query(ctx, `WITH en AS (SELECT log_id, encounter_id FROM encounters en WHERE `+w+`),
dmg AS (SELECT e.source_owner AS actor, sum(e.amount)::BIGINT AS dmg, count(DISTINCT (e.log_id, e.encounter_id)) AS n
  FROM events e JOIN en USING (log_id, encounter_id) JOIN combats c ON c.log_id = e.log_id AND c.combat_id = e.combat_id
  WHERE `+isDamageDone+` AND (e.source_is_player OR e.source <> e.source_owner) GROUP BY 1),
heal AS (SELECT e.source_owner AS actor, sum(e.amount)::BIGINT AS heal
  FROM events e JOIN en USING (log_id, encounter_id)
  WHERE e.event_type IN ('heal','hot') AND e.source_is_player GROUP BY 1)
SELECT actor, coalesce(dmg, 0) AS dmg, coalesce(heal, 0) AS heal, coalesce(n, 0) AS n
FROM dmg FULL JOIN heal USING (actor) WHERE actor IS NOT NULL
ORDER BY dmg + heal DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	for i := range r.Rows {
		out = append(out, Actor{Name: r.str(i, "actor"), Damage: r.i64(i, "dmg"), Healing: r.i64(i, "heal"), Fights: r.i64(i, "n")})
	}
	return out, nil
}

// TrendPoint is one actor's numbers in one encounter.
type TrendPoint struct {
	LogID        string    `json:"log_id"`
	ID           int64     `json:"id"`
	Start        time.Time `json:"start"`
	PrimaryEnemy string    `json:"primary_enemy"`
	Name         string    `json:"name,omitempty"`
	DurationS    int64     `json:"duration_s"`
	Damage       int64     `json:"damage"`
	DPS          float64   `json:"dps"`
	Healing      int64     `json:"healing"`
	HPS          float64   `json:"hps"`
	Share        float64   `json:"damage_share"` // of the raid's damage
}

// Trend returns actor's DPS and HPS per filtered encounter, oldest first.
func (s *Service) Trend(ctx context.Context, f Filter, actor string) ([]TrendPoint, error) {
	out := []TrendPoint{}
	if ok, err := s.ready(ctx, parquet.Encounters, parquet.Events, parquet.Combats); !ok || err != nil {
		return out, err
	}
	w, args := f.where()
	r, err := s.query(ctx, `WITH en AS (SELECT * FROM encounters en WHERE `+w+`),
dmg AS (SELECT e.log_id, e.encounter_id, sum(e.amount)::BIGINT AS dmg
  FROM events e JOIN en USING (log_id, encounter_id) JOIN combats c ON c.log_id = e.log_id AND c.combat_id = e.combat_id
  WHERE `+isDamageDone+` AND e.source_owner = $7 GROUP BY 1, 2),
heal AS (SELECT e.log_id, e.encounter_id, sum(e.amount)::BIGINT AS heal
  FROM events e JOIN en USING (log_id, encounter_id)
  WHERE e.event_type IN ('heal','hot') AND e.source_owner = $7 GROUP BY 1, 2)
SELECT en.log_id, en.encounter_id, en.start_ts, en.primary_enemy, en.name, en.duration_s, en.damage_dealt,
  coalesce(dmg.dmg, 0) AS dmg, coalesce(heal.heal, 0) AS heal
FROM en LEFT JOIN dmg USING (log_id, encounter_id) LEFT JOIN heal USING (log_id, encounter_id)
WHERE dmg.dmg IS NOT NULL OR heal.heal IS NOT NULL
ORDER BY en.start_ts LIMIT 5000`, append(args, actor)...)
	if err != nil {
		return nil, err
	}
	for i := range r.Rows {
		p := TrendPoint{LogID: r.str(i, "log_id"), ID: r.i64(i, "encounter_id"), Start: r.ts(i, "start_ts"),
			PrimaryEnemy: r.str(i, "primary_enemy"), Name: r.str(i, "name"), DurationS: r.i64(i, "duration_s"), Damage: r.i64(i, "dmg"), Healing: r.i64(i, "heal")}
		p.DPS, p.HPS = metrics.Rate(p.Damage, p.DurationS), metrics.Rate(p.Healing, p.DurationS)
		if total := r.i64(i, "damage_dealt"); total > 0 {
			p.Share = float64(p.Damage) / float64(total)
		}
		out = append(out, p)
	}
	return out, nil
}

// --- coverage ---

// Coverage describes how much of the logs the parser understood.
type Coverage struct {
	Lines    int64          `json:"lines"`
	Unparsed int64          `json:"unparsed"`
	ByType   []TypeCount    `json:"by_type"`
	ByDate   []DateCoverage `json:"by_date"`
	Shapes   []Shape        `json:"shapes"`
	// Queries holds the SQL behind each section, for the SQL tab. Keys:
	// by_type, by_date, shapes (when there are unparsed lines).
	Queries map[string]string `json:"queries"`
}

// TypeCount is the number of events of one type.
type TypeCount struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
}

// DateCoverage is parsed vs unparsed lines on one day.
type DateCoverage struct {
	Date     string `json:"date"`
	Lines    int64  `json:"lines"`
	Unparsed int64  `json:"unparsed"`
}

// Shape is a group of similar unparsed lines (numbers replaced by N).
type Shape struct {
	Shape   string `json:"shape"`
	Count   int64  `json:"count"`
	Example string `json:"example"`
}

// Coverage summarises parsed and unparsed lines for f's character/server
// and dates (the other filter fields are ignored).
func (s *Service) Coverage(ctx context.Context, f Filter) (*Coverage, error) {
	c := &Coverage{ByType: []TypeCount{}, ByDate: []DateCoverage{}, Shapes: []Shape{}, Queries: map[string]string{}}
	hasEvents, err := s.ready(ctx, parquet.Events)
	if err != nil {
		return nil, err
	}
	hasUnparsed, err := s.ready(ctx, parquet.Unparsed)
	if err != nil {
		return nil, err
	}
	if !hasEvents {
		return c, nil
	}
	where := `($1 = '' OR x.character = $1) AND ($2 = '' OR x.server = $2)
  AND x.ts::DATE >= coalesce(try_cast($3 AS DATE), DATE '0001-01-01')
  AND x.ts::DATE <= coalesce(try_cast($4 AS DATE), DATE '9999-12-31')`
	args := []any{f.Character, f.Server, f.From, f.To}
	record := func(key, q string) string {
		c.Queries[key] = SQLText(q, args...)
		return q
	}
	byDate := `SELECT strftime(x.ts, '%Y-%m-%d') AS date, count(*) AS lines, 0 AS unparsed FROM events x WHERE ` + where + ` GROUP BY 1`
	if hasUnparsed {
		byDate = `SELECT date, sum(lines)::BIGINT AS lines, sum(unparsed)::BIGINT AS unparsed FROM (
` + byDate + `
UNION ALL
SELECT strftime(x.ts, '%Y-%m-%d'), count(*), count(*) FROM unparsed x WHERE ` + where + ` GROUP BY 1)
GROUP BY 1`
	}
	record("by_date", byDate+"\nORDER BY 1")
	r, err := s.query(ctx, record("by_type", `SELECT x.event_type AS t, count(*) AS n FROM events x WHERE `+where+` GROUP BY 1 ORDER BY 2 DESC`), args...)
	if err != nil {
		return nil, err
	}
	for i := range r.Rows {
		c.ByType = append(c.ByType, TypeCount{Type: r.str(i, "t"), Count: r.i64(i, "n")})
		c.Lines += r.i64(i, "n")
	}
	unparsedDays := map[string]int64{}
	if hasUnparsed {
		if r, err = s.query(ctx, `SELECT strftime(x.ts, '%Y-%m-%d') AS d, count(*) AS n FROM unparsed x WHERE `+where+` GROUP BY 1`, args...); err != nil {
			return nil, err
		}
		for i := range r.Rows {
			unparsedDays[r.str(i, "d")] = r.i64(i, "n")
			c.Unparsed += r.i64(i, "n")
		}
		// Shapes: the line body with numbers collapsed, so "x hits for 12"
		// and "x hits for 340" group together.
		if r, err = s.query(ctx, record("shapes", `WITH b AS (
  SELECT regexp_replace(x.raw, '^\[[^\]]*\]\s*', '') AS body FROM unparsed x WHERE `+where+`)
SELECT regexp_replace(body, '[0-9]+', 'N', 'g') AS shape, count(*) AS n, any_value(body) AS example
FROM b GROUP BY 1 ORDER BY 2 DESC LIMIT 100`), args...); err != nil {
			return nil, err
		}
		for i := range r.Rows {
			c.Shapes = append(c.Shapes, Shape{Shape: r.str(i, "shape"), Count: r.i64(i, "n"), Example: r.str(i, "example")})
		}
	}
	c.Lines += c.Unparsed
	if r, err = s.query(ctx, `SELECT strftime(x.ts, '%Y-%m-%d') AS d, count(*) AS n FROM events x WHERE `+where+` GROUP BY 1 ORDER BY 1`, args...); err != nil {
		return nil, err
	}
	for i := range r.Rows {
		d := r.str(i, "d")
		c.ByDate = append(c.ByDate, DateCoverage{Date: d, Lines: r.i64(i, "n") + unparsedDays[d], Unparsed: unparsedDays[d]})
		delete(unparsedDays, d)
	}
	for d, n := range unparsedDays { // days with only unparsed lines
		c.ByDate = append(c.ByDate, DateCoverage{Date: d, Lines: n, Unparsed: n})
	}
	return c, nil
}

// --- SQL console ---

// ConsoleResult is the SQL console's answer.
type ConsoleResult struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	Truncated bool     `json:"truncated"`
	Millis    int64    `json:"ms"`
}

// MaxConsoleRows caps console results.
const MaxConsoleRows = 1000

// Console runs one read-only query (SELECT, WITH ... SELECT, or FROM ...)
// and returns at most MaxConsoleRows rows. DuckDB itself checks that the
// text is exactly one SELECT statement: only those can be serialised.
func (s *Service) Console(ctx context.Context, q string) (*ConsoleResult, error) {
	q = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(q), ";"))
	if q == "" {
		return nil, fmt.Errorf("empty query")
	}
	chk, err := s.query(ctx, `SELECT json_extract(json_serialize_sql($1), '$.error')::BOOLEAN AS bad,
  json_array_length(json_extract(json_serialize_sql($1), '$.statements')) AS n,
  json_extract_string(json_serialize_sql($1), '$.error_message') AS msg`, q)
	if err != nil {
		return nil, err
	}
	if chk.boolean(0, "bad") {
		msg := chk.str(0, "msg")
		if strings.Contains(msg, "Only SELECT") || msg == "" {
			msg = "only a single SELECT query is allowed"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	if chk.i64(0, "n") != 1 {
		return nil, fmt.Errorf("only a single SELECT query is allowed")
	}
	begin := time.Now()
	res, err := s.DB.Query(ctx, `SELECT * FROM (`+q+`) LIMIT `+fmt.Sprint(MaxConsoleRows+1))
	if err != nil {
		return nil, err
	}
	out := &ConsoleResult{Columns: res.Columns, Rows: [][]any{}, Millis: time.Since(begin).Milliseconds()}
	for i, row := range res.Rows {
		if i == MaxConsoleRows {
			out.Truncated = true
			break
		}
		for j := range row {
			row[j] = JSONValue(row[j])
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}
