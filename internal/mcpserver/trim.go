package mcpserver

import (
	"strings"

	"github.com/PeterHenell/EqlyticsParser/internal/analytics"
)

// defaultSectionRows caps each per-actor section of get_encounter: a raid
// encounter has hundreds of skill rows, too many for an agent's context.
const defaultSectionRows = 25

// Encounter is get_encounter's answer: the detail, with sections cut to
// the biggest rows (they come sorted biggest first) or to one actor.
type Encounter struct {
	*analytics.EncounterDetail
	// Omitted counts, per section, the rows left out.
	Omitted map[string]int `json:"omitted,omitempty"`
}

func trim(d *analytics.EncounterDetail, actor string, maxRows int) *Encounter {
	if maxRows <= 0 {
		maxRows = defaultSectionRows
	}
	out := &Encounter{EncounterDetail: d, Omitted: map[string]int{}}
	d.Damage = section(out, "damage", d.Damage, actor, maxRows, func(r analytics.ActorDamage) string { return r.Actor })
	d.Taken = section(out, "taken", d.Taken, actor, maxRows, func(r analytics.ActorDamage) string { return r.Actor })
	d.Healing = section(out, "healing", d.Healing, actor, maxRows, func(r analytics.ActorHealing) string { return r.Actor })
	d.HealsReceived = section(out, "heals_received", d.HealsReceived, actor, maxRows, func(r analytics.ActorHealing) string { return r.Actor })
	d.DamageSpells = section(out, "damage_spells", d.DamageSpells, actor, maxRows, func(r analytics.SpellRow) string { return r.Actor })
	d.DamageTypes = section(out, "damage_types", d.DamageTypes, actor, maxRows, func(r analytics.DamageTypeRow) string { return r.Actor })
	d.HealSpells = section(out, "heal_spells", d.HealSpells, actor, maxRows, func(r analytics.SpellRow) string { return r.Actor })
	if len(out.Omitted) == 0 {
		out.Omitted = nil
	}
	return out
}

// section keeps actor's rows (all rows when actor is empty), at most n.
func section[T any](e *Encounter, key string, rows []T, actor string, n int, name func(T) string) []T {
	kept := rows[:0:0]
	for _, r := range rows {
		if actor == "" || strings.EqualFold(name(r), actor) {
			kept = append(kept, r)
		}
	}
	if len(kept) > n {
		e.Omitted[key] = len(kept) - n
		kept = kept[:n]
	}
	return kept
}
