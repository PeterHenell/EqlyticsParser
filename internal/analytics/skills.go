package analytics

import (
	"context"
	"sort"
)

// The post-fight breakdown of damage done: hits, misses and crits per actor,
// per skill and per damage type. It is computed from the stored events once
// an encounter has ended and been written to the data folder.

// meleeSkill names a melee attack by the base form of its verb, so a hit
// ("slashes") and a miss ("tries to slash") land on the same skill.
const meleeSkill = `'Melee: ' || regexp_replace(regexp_replace(regexp_replace(coalesce(e.verb, ''),
  'ies$', 'y'), '(sh|ch|ss|x)es$', '\1'), '([^s])s$', '\1')`

// damageKind is the type of damage of a hit.
const damageKind = `CASE e.event_type
  WHEN 'melee' THEN 'Melee'
  WHEN 'spell_damage' THEN 'Spell: ' || coalesce(nullif(e.damage_type, ''), 'other')
  WHEN 'dot' THEN 'Damage over time'
  WHEN 'damage_shield' THEN 'Damage shield'
  WHEN 'proc' THEN 'Proc'
  ELSE e.event_type END`

// MissOutcomes lists the ways an attack fails, in display order. "resist"
// is a resisted spell; the others come from melee "tries to hit" lines.
var MissOutcomes = []string{"miss", "dodge", "parry", "block", "riposte", "absorb", "invulnerable", "resist", "other"}

// DamageTypeRow is one actor's damage of one type (melee, a spell's resist
// type, damage over time, damage shield, proc).
type DamageTypeRow struct {
	Actor     string `json:"actor"`
	Type      string `json:"type"`
	Total     int64  `json:"total"`
	Hits      int64  `json:"hits"`
	Crits     int64  `json:"crits"`
	CritTotal int64  `json:"crit_total"`
	Misses    int64  `json:"misses"`
	Max       int64  `json:"max"`
}

// damageSkillsSQL is one row per actor and skill: hits, crits, misses and
// misses by outcome (o_names, o_counts).
const damageSkillsSQL = `WITH hits AS (
  SELECT coalesce(e.source_owner, '') AS actor,
    CASE WHEN e.event_type = 'melee' THEN ` + meleeSkill + ` ELSE ` + skill + ` END AS spell,
    mode(` + damageKind + `) AS kind,
    sum(e.amount)::BIGINT AS total, count(*) AS n, count(*) FILTER (` + isCrit + `) AS crits,
    coalesce(sum(e.amount) FILTER (` + isCrit + `), 0)::BIGINT AS crit_total, max(e.amount) AS mx, min(e.amount) AS mn
  ` + fightJoin + ` AND ` + isDamageDone + ` GROUP BY 1, 2),
missed AS (
  SELECT coalesce(e.source_owner, '') AS actor,
    CASE WHEN e.event_type = 'miss' THEN ` + meleeSkill + ` ELSE coalesce(e.spell, '') END AS spell,
    CASE WHEN e.event_type = 'resist' THEN 'resist' ELSE coalesce(nullif(e.outcome, ''), 'other') END AS outcome,
    count(*) AS n
  FROM events e LEFT JOIN combats c ON c.log_id = e.log_id AND c.combat_id = e.combat_id
  WHERE e.log_id = $1 AND e.encounter_id = $2 AND (
    (e.event_type = 'miss' AND e.target = c.enemy) OR
    (e.event_type = 'resist' AND e.source_owner IS NOT NULL
      AND e.target IN (SELECT enemy FROM combats WHERE log_id = $1 AND encounter_id = $2)))
  GROUP BY 1, 2, 3),
misses AS (SELECT actor, spell, sum(n)::BIGINT AS misses, list(outcome ORDER BY outcome) AS o_names, list(n ORDER BY outcome) AS o_counts FROM missed GROUP BY 1, 2)
SELECT coalesce(h.actor, m.actor) AS actor, coalesce(h.spell, m.spell) AS spell,
  coalesce(h.kind, CASE WHEN m.spell LIKE 'Melee: %' THEN 'Melee' ELSE 'Spell' END) AS kind,
  coalesce(h.total, 0) AS total, coalesce(h.n, 0) AS n, coalesce(h.crits, 0) AS crits, coalesce(h.crit_total, 0) AS crit_total,
  coalesce(h.mx, 0) AS mx, coalesce(h.mn, 0) AS mn, coalesce(m.misses, 0) AS misses, m.o_names, m.o_counts
FROM hits h FULL JOIN misses m ON h.actor = m.actor AND h.spell = m.spell
ORDER BY total DESC, actor, spell`

// damageTypesSQL sums damageSkillsSQL per actor and type of damage.
const damageTypesSQL = `WITH skills AS (
` + damageSkillsSQL + `)
SELECT actor, kind AS type, sum(total)::BIGINT AS total, sum(n)::BIGINT AS hits, sum(crits)::BIGINT AS crits,
  sum(crit_total)::BIGINT AS crit_total, sum(misses)::BIGINT AS misses, max(mx) AS max
FROM skills GROUP BY 1, 2 ORDER BY total DESC, actor, type`

// damageSkills returns one row per actor and skill with hits, crits and
// misses (resisted spells count as misses of that spell), the same rows
// summed per damage type, and each actor's misses by outcome.
func (s *Service) damageSkills(ctx context.Context, q, logID string, id int64) ([]SpellRow, []DamageTypeRow, map[string]map[string]int64, error) {
	r, err := s.query(ctx, q, logID, id)
	if err != nil {
		return nil, nil, nil, err
	}
	spells := []SpellRow{}
	types := map[[2]string]*DamageTypeRow{}
	outcomes := map[string]map[string]int64{}
	for i := range r.Rows {
		sp := SpellRow{Actor: r.str(i, "actor"), Spell: r.str(i, "spell"), Type: r.str(i, "kind"), Total: r.i64(i, "total"),
			Count: r.i64(i, "n"), Crits: r.i64(i, "crits"), CritTotal: r.i64(i, "crit_total"), Max: r.i64(i, "mx"),
			Min: r.i64(i, "mn"), Misses: r.i64(i, "misses")}
		spells = append(spells, sp)

		k := [2]string{sp.Actor, sp.Type}
		t := types[k]
		if t == nil {
			t = &DamageTypeRow{Actor: sp.Actor, Type: sp.Type}
			types[k] = t
		}
		t.Total += sp.Total
		t.Hits += sp.Count
		t.Crits += sp.Crits
		t.CritTotal += sp.CritTotal
		t.Misses += sp.Misses
		t.Max = max(t.Max, sp.Max)

		names, counts := r.strs(i, "o_names"), r.i64s(i, "o_counts")
		for j := 0; j < len(names) && j < len(counts); j++ {
			if outcomes[sp.Actor] == nil {
				outcomes[sp.Actor] = map[string]int64{}
			}
			outcomes[sp.Actor][names[j]] += counts[j]
		}
	}
	rows := make([]DamageTypeRow, 0, len(types))
	for _, t := range types {
		rows = append(rows, *t)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Total != rows[j].Total {
			return rows[i].Total > rows[j].Total
		}
		if rows[i].Actor != rows[j].Actor {
			return rows[i].Actor < rows[j].Actor
		}
		return rows[i].Type < rows[j].Type
	})
	return spells, rows, outcomes, nil
}
