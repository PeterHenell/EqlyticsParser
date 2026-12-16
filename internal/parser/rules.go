package parser

import (
	"regexp"
	"strings"

	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// Building blocks shared by the patterns below. Patterns run against the line
// body (timestamp already removed), are anchored at both ends and are
// case-sensitive: the game's casing is consistent, and the few self forms
// (You / YOU / your / YOUR) are listed explicitly.
const (
	// name matches actors: NPCs with spaces, backticks, hyphens, colons,
	// commas and parentheses ("Gregan, Overseer of the Sands",
	// "Mayong Mistmoore(Distracted)", "Zi-Thuuli of the Granite Claw",
	// "Stormfur`s pet").
	name = "[A-Za-z0-9][A-Za-z0-9 '`\\-:,().]*?"
	// amt allows a sign: the client logs a few negative heals.
	amt = `-?\d+`
	// mod is the optional trailing "(Critical Twincast)" modifier block.
	mod = `(?: \((?P<mod>[^()]+)\))?`
)

var meleeVerbs = "backstabs|backstab|bashes|bash|bites|bite|claws|claw|crushes|crush|frenzies on|frenzy on|gores|gore|hits|hit|kicks|kick|learns|learn|mauls|maul|punches|punch|pierces|pierce|rends|rend|shoots|shoot|slashes|slash|slams|slam|slices|slice|smashes|smash|stings|sting|strikes|strike|sweeps|sweep"

// rule is one line shape. The prefilter is a cheap substring test so most
// lines only ever touch one or two regexes.
type rule struct {
	name  string
	typ   model.EventType
	any   []string // body must contain at least one of these; empty = no prefilter
	re    *regexp.Regexp
	build func(ev *model.Event, g groups) bool // false rejects the match (try next rule)
}

func re(s string) *regexp.Regexp { return regexp.MustCompile("^" + s + "$") }

// rules are tried in order; the first match wins. Order matters only where
// shapes overlap, and the comments say why.
var rules = []rule{
	// Chat first, so quoted text ("... points of damage ...") never
	// matches a combat shape.
	{
		name: "chat", typ: model.Chat, any: []string{", '"},
		re: re(`(?P<src>` + name + `) (?:says?|tells?|told|shouts?|auctions?)(?: [^']*?)?, '(?s:.*)'`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source = self(g.s("src"))
			return true
		},
	},
	{
		// /who output: "[85 Cleric] Name (Iksar) <Guild>", "[ANONYMOUS] Name <Guild>".
		// The body starts with "[", which no other shape does.
		name: "who", typ: model.Who, any: []string{"["},
		re: re(` ?\[(?:(?P<lvl>\d+) (?P<class>[A-Za-z ]+?)|ANONYMOUS)\] (?P<src>[A-Z][a-z]+)(?: \([A-Za-z ]+\))?(?: <(?P<guild>[^>]+)>)? *`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Verb, ev.Item = g.s("src"), g.s("class"), g.s("guild")
			if l := g.s("lvl"); l != "" {
				return setAmount(ev, l)
			}
			return true
		},
	},
	{
		// Emulator servers (EQEmu): a damage shield hit on someone, no source.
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
		// Emulator servers: a spell landing on you, then the damage, no caster.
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
		// X slashes Y for N points of damage. (Critical)
		// X hit Y for N points of fire damage by Spell Rk. II. (Critical Twincast)
		// X hit Y for N points of non-melee damage.  (proc)
		name: "damage", typ: model.Melee, any: []string{" point"},
		re: re(`(?:(?P<src>` + name + `)| *) (?P<verb>` + meleeVerbs + `) (?P<tgt>` + name + `) for (?P<amt>` + amt + `) points? of (?:(?P<dtype>[a-z\-]+) )?damage(?: by (?P<spell>.+?))?\.` + mod),
		build: func(ev *model.Event, g groups) bool {
			ev.Source = self(g.s("src"))
			ev.Verb = strings.TrimSuffix(g.s("verb"), " on")
			ev.Target = reflexive(self(g.s("tgt")), ev.Source)
			ev.DamageType = g.s("dtype")
			ev.Spell = g.s("spell")
			spellInParens(ev, g)
			switch {
			case ev.Spell != "":
				ev.Type = model.SpellDamage
			case ev.DamageType == "non-melee":
				ev.Type = model.Proc
			}
			return setAmount(ev, g.s("amt"))
		},
	},
	{
		// Y is pierced by X's thorns for N points of non-melee damage.
		// Y is tormented by YOUR frost for N points of non-melee damage.
		name: "damage_shield", typ: model.DamageShield, any: []string{"non-melee"},
		re: re(`(?P<tgt>` + name + `) is (?P<verb>[a-z]+) by (?:YOUR|(?P<src>` + name + `)'s) (?P<spell>[a-z ]+) for (?P<amt>` + amt + `) points? of non-melee damage\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source = g.s("src")
			if ev.Source == "" {
				ev.Source = model.Self
			}
			ev.Target = self(g.s("tgt"))
			ev.Verb, ev.Spell, ev.DamageType = g.s("verb"), g.s("spell"), "non-melee"
			return setAmount(ev, g.s("amt"))
		},
	},
	{
		// An aquadervish's mind burns from Janny's feedback for N points of non-melee damage.
		name: "damage_shield_from", typ: model.DamageShield, any: []string{"non-melee"},
		re: re(`(?P<tgt>` + name + `)'s (?P<verb>[a-z ]+?) from (?:YOUR|(?P<src>` + name + `)'s) (?P<spell>[a-z ]+) for (?P<amt>` + amt + `) points? of non-melee damage\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source = g.s("src")
			if ev.Source == "" {
				ev.Source = model.Self
			}
			ev.Target = self(g.s("tgt"))
			ev.Verb, ev.Spell, ev.DamageType = g.s("verb"), g.s("spell"), "non-melee"
			return setAmount(ev, g.s("amt"))
		},
	},
	{
		// Y was chilled to the bone for N points of non-melee damage.  (no source)
		name: "damage_shield_noactor", typ: model.DamageShield, any: []string{"non-melee"},
		re: re(`(?P<tgt>` + name + `) was (?P<spell>[a-z ]+) for (?P<amt>` + amt + `) points? of non-melee damage\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Target = self(g.s("tgt"))
			ev.Spell, ev.DamageType = g.s("spell"), "non-melee"
			return setAmount(ev, g.s("amt"))
		},
	},
	{
		// You were hit by non-melee for N damage.  (unattributed non-melee damage)
		name: "nonmelee_taken", typ: model.Proc, any: []string{" were hit by "},
		re: re(`(?P<tgt>` + name + `) (?:was|were) hit by (?P<dtype>[a-z\-]+) for (?P<amt>` + amt + `)(?: points?(?: of)?)? damage\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Target, ev.DamageType, ev.Verb = self(g.s("tgt")), g.s("dtype"), "hit"
			return setAmount(ev, g.s("amt"))
		},
	},
	{
		// Y has been healed for A (B) hit points by Spell.  (no healer named)
		// Before "heal", which would otherwise read "Y has been" as the healer.
		// Y has been healed over time for A (B) hit points by Spell.
		name: "heal_passive", typ: model.Heal, any: []string{" has been healed "},
		re:    re(`(?P<tgt>` + name + `) ha(?:s|ve) been healed(?P<hot> over time)? for (?P<amt>` + amt + `)(?: \((?P<int>\d+)\))? hit points(?: by (?P<spell>.+?))?\.` + mod),
		build: buildHeal,
	},
	{
		// X healed Y for A (B) hit points by Spell. (Critical)
		// X healed himself over time for A (B) hit points by Spell.
		name: "heal", typ: model.Heal, any: []string{" healed "},
		re:    re(`(?P<src>` + name + `) healed (?P<tgt>` + name + `)(?P<hot> over time)? for (?P<amt>` + amt + `)(?: \((?P<int>\d+)\))? hit points(?: by (?P<spell>.+?))?\.` + mod),
		build: buildHeal,
	},
	{
		// Emulator servers: X has healed Y for N points of damage. (Spell)
		// Pets show as "Pet (Owner: X)"; the spell is in the brackets.
		name: "heal_emu", typ: model.Heal, any: []string{" has healed "},
		re:    re(`(?P<src>` + name + `) has healed (?P<tgt>` + name + `) for (?P<amt>` + amt + `) points? of damage\.` + mod),
		build: buildEmuHeal,
	},
	{
		// Emulator servers: You have been healed for N points of damage.
		// (lifetap and similar returns; no healer or spell named)
		name: "heal_emu_passive", typ: model.Heal, any: []string{" been healed for "},
		re:    re(`(?P<tgt>` + name + `) ha(?:s|ve) been healed for (?P<amt>` + amt + `) points? of damage\.` + mod),
		build: buildEmuHeal,
	},
	{
		// The gods have healed Y for N points of damage.  (divine intervention)
		name: "heal_gods", typ: model.Heal, any: []string{"The gods have healed "},
		re:    re(`(?P<src>The gods) have healed (?P<tgt>` + name + `) for (?P<amt>` + amt + `) points? of damage\.`),
		build: buildHeal,
	},
	{
		// Y has taken N damage from your Spell. (Critical)
		name: "dot_self", typ: model.DoT, any: []string{" taken "},
		re: re(`(?P<tgt>` + name + `) ha(?:s|ve) taken (?P<amt>` + amt + `) damage from your (?P<spell>.+?)\.` + mod),
		build: func(ev *model.Event, g groups) bool {
			ev.Source = model.Self
			return buildDoT(ev, g)
		},
	},
	{
		// Y has taken N damage from Spell by X.
		name: "dot", typ: model.DoT, any: []string{" taken "},
		re:    re(`(?P<tgt>` + name + `) ha(?:s|ve) taken (?P<amt>` + amt + `) damage from (?P<spell>.+?) by (?P<src>` + name + `)\.` + mod),
		build: buildDoT,
	},
	{
		// Y has taken N damage by Spell.  /  You have taken N damage from Spell.  (no source)
		name: "dot_noactor", typ: model.DoT, any: []string{" taken "},
		re:    re(`(?P<tgt>` + name + `) ha(?:s|ve) taken (?P<amt>` + amt + `) damage (?:by|from) (?P<spell>.+?)\.` + mod),
		build: buildDoT,
	},
	{
		// X tries to hit Y, but Y dodges! (Wild Rampage)
		// X tries to frenzy on Y, but misses!
		name: "miss", typ: model.Miss, any: []string{" to "},
		re: re(`(?P<src>` + name + `) tr(?:y|ies) to (?P<verb>[a-z]+)(?: on)? (?P<tgt>` + name + `), but (?P<what>[^!]+)!` + mod),
		build: func(ev *model.Event, g groups) bool {
			ev.Source = self(g.s("src"))
			ev.Target = reflexive(self(g.s("tgt")), ev.Source)
			ev.Verb = g.s("verb")
			ev.Outcome = missOutcome(g.s("what"))
			return true
		},
	},
	{
		// Y has been slain by X!
		name: "slain", typ: model.Slain, any: []string{" slain "},
		re: re(`(?P<tgt>` + name + `) ha(?:s|ve) been slain by (?P<src>` + name + `)!`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Target = self(g.s("src")), self(g.s("tgt"))
			return true
		},
	},
	{
		// You have slain Y!
		name: "slain_by_you", typ: model.Slain, any: []string{"You have slain "},
		re: re(`You have slain (?P<tgt>` + name + `)!`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Target = model.Self, g.s("tgt")
			return true
		},
	},
	{
		// Y died.
		name: "died", typ: model.Slain, any: []string{" died."},
		re: re(`(?P<tgt>` + name + `) died\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Target = self(g.s("tgt"))
			return true
		},
	},
	{
		// Y resisted your Spell!  /  You resist X's Spell!  /  Y resisted X's Spell!
		name: "resist", typ: model.Resist, any: []string{" resist"},
		re: re(`(?P<tgt>` + name + `) resist(?:ed|s)? (?:your|(?P<src>` + name + `)'s) (?P<spell>[^!]+?)!`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source = g.s("src")
			if ev.Source == "" {
				ev.Source = model.Self
			}
			ev.Target = self(g.s("tgt"))
			ev.Spell = g.s("spell")
			return true
		},
	},
	{
		// X begins casting Spell.  /  You begin singing Song.
		name: "begin_cast", typ: model.BeginCast, any: []string{" begin"},
		re: re(`(?P<src>` + name + `) begins? (?P<verb>casting|singing) (?P<spell>.+?)\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Verb, ev.Spell = self(g.s("src")), g.s("verb"), g.s("spell")
			return true
		},
	},
	{
		// X's Spell spell is interrupted.  /  X's Spell spell fizzles!
		name: "interrupt", typ: model.Interrupt, any: []string{" spell "},
		re: re(`(?:Your|(?P<src>` + name + `)'s) (?P<spell>.+?) spell (?P<verb>is interrupted\.|fizzles!)`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source = g.s("src")
			if ev.Source == "" {
				ev.Source = model.Self
			}
			ev.Spell = g.s("spell")
			ev.Verb = "interrupted"
			if strings.HasPrefix(g.s("verb"), "fizzles") {
				ev.Verb = "fizzled"
			}
			return true
		},
	},
	{
		// X activates Speed Focus Discipline.
		name: "disc", typ: model.Disc, any: []string{" activate"},
		re: re(`(?P<src>` + name + `) activates? (?P<spell>.+?)(?: Discipline)?\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Spell = self(g.s("src")), g.s("spell")
			return true
		},
	},
	{
		// Y is cured of Spell by X.
		name: "cured", typ: model.Cured, any: []string{" cured of "},
		re: re(`(?P<tgt>` + name + `) (?:is|are) cured of (?P<spell>.+?) by (?P<src>` + name + `)\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Target, ev.Spell = self(g.s("src")), self(g.s("tgt")), g.s("spell")
			return true
		},
	},
	{
		// --You have looted a Item from Y's corpse.--
		name: "loot", typ: model.Loot, any: []string{" looted "},
		re: re(`--(?P<src>` + name + `) ha(?:s|ve) looted (?P<qty>an?|\d+) (?P<item>.+?) from (?P<tgt>.+?)\.--`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Target, ev.Item = self(g.s("src")), g.s("tgt"), g.s("item")
			ev.ItemQty = 1
			if q := g.s("qty"); q != "a" && q != "an" {
				ev.ItemQty = atoi(q)
			}
			return true
		},
	},
	{
		// X rolled a 371 on Diamond.
		name: "roll", typ: model.Roll, any: []string{" rolled a "},
		re: re(`(?P<src>` + name + `) rolled a (?P<amt>\d+) on (?P<item>.+?)\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Item = self(g.s("src")), g.s("item")
			return setAmount(ev, g.s("amt"))
		},
	},
	{
		// X won the need roll on 1 item(s): Diamond with a roll of 978.
		name: "roll_won", typ: model.Roll, any: []string{" roll on "},
		re: re(`(?P<src>` + name + `) won the (?P<verb>[a-z]+) roll on (?P<qty>\d+) item\(s\): (?P<item>.+?) with a roll of (?P<amt>\d+)\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Item, ev.ItemQty = self(g.s("src")), g.s("item"), atoi(g.s("qty"))
			ev.Verb = "won " + g.s("verb")
			return setAmount(ev, g.s("amt"))
		},
	},
	{
		// X joined the raid.  /  X has left the raid.  /  You have joined the raid.
		name: "raid", typ: model.Raid, any: []string{" the raid."},
		re: re(`(?P<src>` + name + `)(?: has| have)? (?P<verb>joined|left) the raid\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Verb = self(g.s("src")), g.s("verb")
			return true
		},
	},
	{
		name: "raid_disbanded", typ: model.Raid, any: []string{"Your raid was disbanded."},
		re: re(`Your raid was disbanded\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Verb = model.Self, "left"
			return true
		},
	},
	{
		// X is infused with ultimate power.  (spell landing text; catch-all)
		// Must stay last and must not take lines with digits, so it can never
		// swallow a line that carries an amount again.
		name: "affected", typ: model.Affected, any: []string{" is "},
		re: re(`(?P<src>[A-Za-z][A-Za-z '` + "`" + `\-,]*?) is (?P<spell>[^0-9]+?)\.`),
		build: func(ev *model.Event, g groups) bool {
			ev.Source, ev.Spell = self(g.s("src")), g.s("spell")
			return true
		},
	},
}

func buildHeal(ev *model.Event, g groups) bool {
	if g.s("hot") != "" {
		ev.Type = model.HoT
	}
	ev.Source = self(g.s("src"))
	ev.Target = reflexive(self(g.s("tgt")), ev.Source)
	ev.Spell = g.s("spell")
	ev.Verb = "healed"
	if !setAmount(ev, g.s("amt")) {
		return false
	}
	ev.Intended = ev.Amount
	if s := g.s("int"); s != "" {
		ev.Intended = atoi(s)
		ev.Overheal = ev.Intended - ev.Amount
	}
	return true
}

func buildDoT(ev *model.Event, g groups) bool {
	if ev.Source == "" {
		ev.Source = self(g.s("src"))
	}
	ev.Target = self(g.s("tgt"))
	ev.Spell = g.s("spell")
	return setAmount(ev, g.s("amt"))
}

func buildEmuHeal(ev *model.Event, g groups) bool {
	if !buildHeal(ev, g) {
		return false
	}
	spellInParens(ev, g)
	return true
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
