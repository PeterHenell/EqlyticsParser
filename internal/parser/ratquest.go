package parser

import (
	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// RatquestEmu reads logs from the Ratquest custom EQEmu server. It knows the
// live shapes plus these:
//
//   - "Lava sears your skin.  You have taken N points of damage." (enemy
//     spells on you; the caster is not named)
//   - "X was hit by non-melee for N points of damage." (damage shields)
//   - "X hit Y for N points of non-melee damage. (Spell)": the bracket names
//     the spell, where the live client lists modifiers
//   - "X has healed Y for N points of damage. (Spell)" and
//     "You have been healed for N points of damage." (no caster: the one
//     healed is the source, the spell is model.UnnamedHeal)
//   - "You perform an exceptional heal! (N)" before a critical heal
//   - "Flow scores a critical hit! (N)" / "Flow lands a Crippling Blow!(N)"
//     after a critical melee hit
//   - "[NMS] ..." loot and money lines (see ratquestLootRules)
//   - "You deliver a critical blast! (N) (Spell)" before critical spell damage
var RatquestEmu = func() *Parser {
	p := newParser("ratquest-emu", "Ratquest emu parser",
		"Ratquest custom EQEmu server", []string{"ratquest"}, ratquestRules())
	p.CritAfterHit = true
	return p
}()

func ratquestRules() []rule {
	extra := []rule{
		{
			// A damage shield hit on someone, no source.
			// Y was hit by non-melee for N points of damage.
			// Before "damage", which would read "Y was" as the attacker.
			name: "damage_shield_hit", typ: model.DamageShield, any: []string{" was hit by non-melee "},
			re: re(` *(?P<tgt>` + name + `) was hit by non-melee for (?P<amt>` + amt + `) points? of damage\.`),
			build: func(ev *model.Event, g groups) bool {
				ev.Target, ev.Verb, ev.DamageType = self(g.s("tgt")), "hit", "non-melee"
				return setAmount(ev, g.s("amt"))
			},
		},
		{
			// A spell landing on you, then the damage, no caster.
			// Lava sears your skin.  You have taken 387 points of damage.
			// The landing text is kept as the spell: it is the only name the log gives.
			name: "spell_taken", typ: model.SpellDamage, any: []string{"You have taken "},
			re: re(`(?P<spell>.+?)\.\s+You have taken (?P<amt>` + amt + `) points? of damage\.`),
			build: func(ev *model.Event, g groups) bool {
				ev.Target, ev.Spell, ev.Verb = model.Self, g.s("spell"), "hit"
				return setAmount(ev, g.s("amt"))
			},
		},
		{
			// X has healed Y for N points of damage. (Spell)
			// Pets show as "Pet (Owner: X)"; the spell is in the brackets.
			name: "heal_emu", typ: model.Heal, any: []string{" has healed "},
			re:    re(`(?P<src>` + name + `) has healed (?P<tgt>` + name + `) for (?P<amt>` + amt + `) points? of damage\.` + mod),
			build: buildEmuHeal,
		},
		{
			// You perform an exceptional heal! (622)
			// Comes right before the heal it makes critical (or alone when
			// the target was at full health). Verb "heal"; the enricher
			// marks the heal.
			name: "heal_crit", typ: model.Crit, any: []string{" an exceptional heal! "},
			re: re(`(?P<src>` + name + `) performs? an exceptional heal! \((?P<amt>` + amt + `)\)`),
			build: func(ev *model.Event, g groups) bool {
				ev.Source, ev.Verb = self(g.s("src")), "heal"
				return setAmount(ev, g.s("amt"))
			},
		},
		{
			// Flow scores a critical hit! (700)
			// Flow lands a Crippling Blow!(18067)
			// Logged after the melee hit they make critical; the enricher
			// marks the hit. Verb "melee".
			name: "melee_crit", typ: model.Crit, any: []string{" scores a critical hit! ", " lands a Crippling Blow!"},
			re: re(`(?P<src>` + name + `) (?:scores a critical hit! |lands a (?P<cb>Crippling Blow)!)\((?P<amt>` + amt + `)\)`),
			build: func(ev *model.Event, g groups) bool {
				ev.Source, ev.Verb = self(g.s("src")), "melee"
				if cb := g.s("cb"); cb != "" {
					ev.Modifiers = []string{cb}
				}
				return setAmount(ev, g.s("amt"))
			},
		},
		{
			// You deliver a critical blast! (622) (Strike of the Chosen)
			// Comes a few lines before the spell damage it makes critical;
			// the enricher marks it. Verb "spell".
			name: "spell_crit", typ: model.Crit, any: []string{" a critical blast! "},
			re: re(`(?P<src>` + name + `) delivers? a critical blast! \((?P<amt>` + amt + `)\)(?: \((?P<spell>[^()]+)\))?`),
			build: func(ev *model.Event, g groups) bool {
				ev.Source, ev.Verb, ev.Spell = self(g.s("src")), "spell", g.s("spell")
				return setAmount(ev, g.s("amt"))
			},
		},
		{
			// You have been healed for N points of damage.
			// The server logs this for heals with no caster (melee lifetap,
			// lifetap returns, scripted heals), so the one healed is the
			// source. No spell is named: it is model.UnnamedHeal until the
			// enricher can tell more.
			name: "heal_emu_passive", typ: model.Heal, any: []string{" been healed for "},
			re: re(`(?P<tgt>` + name + `) ha(?:s|ve) been healed for (?P<amt>` + amt + `) points? of damage\.` + mod),
			build: func(ev *model.Event, g groups) bool {
				if !buildEmuHeal(ev, g) {
					return false
				}
				ev.Source = ev.Target
				if ev.Spell == "" {
					ev.Spell = model.UnnamedHeal
				}
				return true
			},
		},
	}
	var out []rule
	for _, r := range liveRules {
		if r.name == "damage" {
			out = append(out, extra...)
			r = r.wrap(spellInParens)
		}
		out = append(out, r)
	}
	out = append(out, moneyRules...)
	return append(out, ratquestLootRules...)
}

func buildEmuHeal(ev *model.Event, g groups) bool {
	if !buildHeal(ev, g) {
		return false
	}
	spellInParens(ev, g)
	return true
}

// wrap returns a copy of r that runs after after a successful build.
func (r rule) wrap(after func(*model.Event, groups)) rule {
	build := r.build
	r.build = func(ev *model.Event, g groups) bool {
		if !build(ev, g) {
			return false
		}
		after(ev, g)
		if ev.Spell != "" && ev.Type == model.Proc {
			ev.Type = model.SpellDamage
		}
		return true
	}
	return r
}

// knownModifiers are the words the live client puts in a trailing bracket
// ("(Critical Twincast)"). Emulator servers put the spell name there
// instead ("(Strike of the Chosen)"), so a bracket made of anything else is
// read as the spell.
var knownModifiers = map[string]bool{
	"Critical": true, "Twincast": true, "Lucky": true, "Riposte": true, "Strikethrough": true,
	"Flurry": true, "Rampage": true, "Wild Rampage": true, "Crippling Blow": true, "Deadly Strike": true,
	"Finishing Blow": true, "Headshot": true, "Assassinate": true, "Locked": true, "Double Bow Shot": true,
	"Slay Undead": true,
}

// spellInParens moves a trailing bracket that is not a modifier list into
// Spell, when the line named no spell otherwise. It turns non-melee damage
// with a named spell into spell damage.
func spellInParens(ev *model.Event, g groups) {
	if ev.Spell != "" || len(ev.Modifiers) == 0 {
		return
	}
	for _, m := range ev.Modifiers {
		if !knownModifiers[m] {
			ev.Spell, ev.Modifiers = g.s("mod"), nil
			return
		}
	}
}
