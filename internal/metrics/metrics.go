// Package metrics holds the metric definitions shared by the realtime
// aggregator (internal/live) and the analytics queries (DuckDB), so both
// count the same thing. A test checks that they agree on the same fight.
//
//   - Damage done: damage events (melee, spell_damage, proc, damage_shield,
//     dot) in a fight whose target is that fight's enemy, summed by
//     source_owner (pets count for their owner). Unnamed sources count as "".
//   - Damage taken: damage events in a fight whose source is the fight's
//     enemy, summed by target.
//   - Healing: heal and hot events during an encounter, summed by
//     source_owner: effective = amount, overheal = intended - amount.
//   - DPS / HPS: total divided by the encounter's duration in seconds
//     (inclusive: an encounter from 20:00:00 to 20:00:09 lasts 10 s).
package metrics

import "github.com/PeterHenell/EqlyticsParser/internal/model"

// DamageTypes are the event types that deal damage.
var DamageTypes = []model.EventType{model.Melee, model.SpellDamage, model.Proc, model.DamageShield, model.DoT}

// damageTypesSQL is DamageTypes as an SQL list.
const damageTypesSQL = `('melee','spell_damage','proc','damage_shield','dot')`

// IsDamageDone reports whether ev is damage to the enemy of its fight.
func IsDamageDone(ev *model.Event, enemy string) bool {
	return ev.CombatID != 0 && ev.IsDamage() && ev.Target == enemy
}

// IsDamageTaken reports whether ev is damage from the enemy of its fight.
// Damage with no attacker named counts too: the enricher only puts it in a
// fight when its target is friendly.
func IsDamageTaken(ev *model.Event, enemy string) bool {
	return ev.CombatID != 0 && ev.IsDamage() && (ev.Source == enemy || ev.Source == "") && ev.Target != enemy
}

// IsHealing reports whether ev is healing inside an encounter.
func IsHealing(ev *model.Event) bool { return ev.EncounterID != 0 && ev.IsHeal() }

// Rate returns total per second over an inclusive duration (min 1 s).
func Rate(total, durationS int64) float64 {
	if durationS < 1 {
		durationS = 1
	}
	return float64(total) / float64(durationS)
}

// SQL for the same metrics over the DuckDB views (see internal/store/duck).
// Parameters: $1 = log_id, $2 = encounter_id.
const (
	DamageDoneByActorSQL = `
SELECT coalesce(e.source_owner, '') AS actor, sum(e.amount) AS total
FROM events e JOIN combats c ON c.log_id = e.log_id AND c.combat_id = e.combat_id
WHERE e.log_id = $1 AND e.encounter_id = $2
  AND e.event_type IN ` + damageTypesSQL + ` AND e.target = c.enemy
GROUP BY 1`

	DamageTakenByActorSQL = `
SELECT coalesce(e.target, '') AS actor, sum(e.amount) AS total
FROM events e JOIN combats c ON c.log_id = e.log_id AND c.combat_id = e.combat_id
WHERE e.log_id = $1 AND e.encounter_id = $2
  AND e.event_type IN ` + damageTypesSQL + ` AND (e.source = c.enemy OR coalesce(e.source, '') = '') AND e.target <> c.enemy
GROUP BY 1`

	HealingByActorSQL = `
SELECT coalesce(e.source_owner, '') AS actor, sum(e.amount) AS effective, sum(e.overheal) AS overheal
FROM events e
WHERE e.log_id = $1 AND e.encounter_id = $2 AND e.event_type IN ('heal','hot')
GROUP BY 1`

	EncounterDurationSQL = `SELECT duration_s FROM encounters WHERE log_id = $1 AND encounter_id = $2`
)
