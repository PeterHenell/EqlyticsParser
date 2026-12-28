package parser

import (
	"testing"

	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// ratquestCases are real lines from a Ratquest (custom EQEmu) log.
var ratquestCases = []struct {
	line string
	want model.Event
}{
	// Damage shield on an NPC: "X was" is not an attacker.
	{"[Wed Dec 09 14:23:54 2026] an elemental warrior was hit by non-melee for 11 points of damage.",
		model.Event{Type: model.DamageShield, Target: "an elemental warrior", Verb: "hit", DamageType: "non-melee", Amount: 11}},
	{"[Sun Dec 13 00:11:48 2026]  Tunare was hit by non-melee for 11 points of damage.",
		model.Event{Type: model.DamageShield, Target: "Tunare", Verb: "hit", DamageType: "non-melee", Amount: 11}},
	// Enemy spell on you: landing text, then the damage, no caster named.
	{"[Wed Dec 09 14:30:00 2026] Lava sears your skin.  You have taken 387 points of damage.",
		model.Event{Type: model.SpellDamage, Target: "You", Verb: "hit", Spell: "Lava sears your skin", Amount: 387}},
	{"[Wed Dec 09 14:30:00 2026] You are struck by a sudden force.  You have taken 1 point of damage.",
		model.Event{Type: model.SpellDamage, Target: "You", Verb: "hit", Spell: "You are struck by a sudden force", Amount: 1}},
	// The bracket after non-melee damage names the spell, not modifiers.
	{"[Wed Dec 09 14:23:58 2026] Flow hit an elemental warrior for 355 points of non-melee damage. (Press the Attack)",
		model.Event{Type: model.SpellDamage, Source: "Flow", Target: "an elemental warrior", Verb: "hit", DamageType: "non-melee", Spell: "Press the Attack", Amount: 355}},
	{"[Thu Dec 10 16:28:58 2026] Bzzzt hit Flow for 50 points of non-melee damage. (Deadly Poison)",
		model.Event{Type: model.SpellDamage, Source: "Bzzzt", Target: "Flow", Verb: "hit", DamageType: "non-melee", Spell: "Deadly Poison", Amount: 50}},
	{"[Wed Dec 09 14:23:58 2026] an elemental monstrosity (Owner: Flow) hit an elemental warrior for 71 points of non-melee damage. (Chaotic Feedback)",
		model.Event{Type: model.SpellDamage, Source: "an elemental monstrosity (Owner: Flow)", Target: "an elemental warrior", Verb: "hit", DamageType: "non-melee", Spell: "Chaotic Feedback", Amount: 71}},
	// A real modifier bracket is still a modifier.
	{"[Wed Dec 09 17:28:24 2026] Innoruuk hits YOU for 516 points of damage. (Rampage)",
		model.Event{Type: model.Melee, Source: "Innoruuk", Target: "You", Verb: "hits", Amount: 516, Modifiers: []string{"Rampage"}}},
	// Melee crits, logged after the hit.
	{"[Wed Dec 16 08:44:05 2026] Flow scores a critical hit! (700)",
		model.Event{Type: model.Crit, Source: "Flow", Verb: "melee", Amount: 700}},
	{"[Wed Dec 16 09:50:47 2026] Flow lands a Crippling Blow!(18067)",
		model.Event{Type: model.Crit, Source: "Flow", Verb: "melee", Amount: 18067, Modifiers: []string{"Crippling Blow"}}},
	// Spell crits, logged before the damage.
	{"[Wed Dec 16 08:44:09 2026] You deliver a critical blast! (622) (Strike of the Chosen)",
		model.Event{Type: model.Crit, Source: "You", Verb: "spell", Spell: "Strike of the Chosen", Amount: 622}},
	// Heals.
	{"[Wed Dec 16 08:44:07 2026] You perform an exceptional heal! (622)",
		model.Event{Type: model.Crit, Source: "You", Verb: "heal", Amount: 622}},
	{"[Wed Dec 16 08:44:07 2026] Chikubi performs an exceptional heal! (1244)",
		model.Event{Type: model.Crit, Source: "Chikubi", Verb: "heal", Amount: 1244}},
	{"[Wed Dec 09 14:30:00 2026] Flow has healed herself for 438 points of damage. (Killing Spree)",
		model.Event{Type: model.Heal, Source: "Flow", Target: "Flow", Verb: "healed", Spell: "Killing Spree", Amount: 438, Intended: 438}},
	{"[Sun Dec 13 19:44:58 2026] Flow`s Doppelganger Azia (Owner: Flow) has healed Flow for 516 points of damage. (Healing Burst V)",
		model.Event{Type: model.Heal, Source: "Flow`s Doppelganger Azia (Owner: Flow)", Target: "Flow", Verb: "healed", Spell: "Healing Burst V", Amount: 516, Intended: 516}},
	{"[Wed Dec 09 14:30:00 2026] You have been healed for 193 points of damage.",
		model.Event{Type: model.Heal, Source: "You", Target: "You", Verb: "healed", Spell: model.UnnamedHeal, Amount: 193, Intended: 193}},
	// Loot and money.
	{"[Wed Dec 09 16:01:30 2026] [NMS] Lustrous Russet Gauntlets (Legendary) added to inventory.",
		model.Event{Type: model.Loot, Source: "You", Verb: "inventory", Item: "Lustrous Russet Gauntlets (Legendary)", ItemQty: 1}},
	{"[Wed Dec 09 16:01:30 2026] [NMS] Fire Opal added to your bank.",
		model.Event{Type: model.Loot, Source: "You", Verb: "bank", Item: "Fire Opal", ItemQty: 1}},
	{"[Wed Dec 09 16:02:51 2026] [NMS] Rune of Crippling sold for 3 platinum and 5 gold.",
		model.Event{Type: model.Loot, Source: "You", Verb: "sold", Item: "Rune of Crippling", ItemQty: 1, Amount: 3500}},
	{"[Wed Dec 09 16:02:51 2026] [NMS] Staff of Forbidden Rites (Enchanted) sold for 2,150 platinum.",
		model.Event{Type: model.Loot, Source: "You", Verb: "sold", Item: "Staff of Forbidden Rites (Enchanted)", ItemQty: 1, Amount: 2_150_000}},
	{"[Wed Dec 09 16:02:51 2026] [NMS] Shissar Fangs (Enchanted) has no sell value - destroyed.",
		model.Event{Type: model.Loot, Source: "You", Verb: "destroyed", Item: "Shissar Fangs (Enchanted)", ItemQty: 1}},
	{"[Wed Dec 09 16:01:57 2026] [NMS] You receive 1 gold, 1 silver, and 7 copper.",
		model.Event{Type: model.Money, Source: "You", Verb: "corpse", Amount: 117}},
	{"[Wed Dec 09 18:03:26 2026] You receive 1000 platinum .",
		model.Event{Type: model.Money, Source: "You", Verb: "received", Amount: 1_000_000}},
	{"[Thu Dec 10 09:34:26 2026] You receive 16 platinum 4 gold 3 silver 2 copper from Sane for the Hotof's Bracer (Legendary)(s).",
		model.Event{Type: model.Sold, Source: "You", Target: "Sane", Item: "Hotof's Bracer (Legendary)", ItemQty: 1, Amount: 16432}},
	// Not money.
	{"[Wed Dec 09 17:13:32 2026] You receive 1 Emperor's Favor.", model.Event{Type: model.Unknown}},
	{"[Wed Dec 09 17:13:32 2026] Bob says, '[NMS] Fire Opal added to inventory.'", model.Event{Type: model.Chat, Source: "Bob"}},
}

func TestRatquestCases(t *testing.T) {
	for _, tc := range ratquestCases {
		got, err := RatquestEmu.ParseLine(tc.line)
		if err != nil {
			t.Errorf("%s: %v", tc.line, err)
			continue
		}
		checkEvent(t, tc.line, got, tc.want)
	}
}

// Ratquest reads live logs the same as Live does.
func TestRatquestKeepsLiveShapes(t *testing.T) {
	for _, tc := range gapCases {
		got, _ := RatquestEmu.ParseLine(tc.line)
		checkEvent(t, tc.line, got, tc.want)
	}
}

// Live keeps reading the bracket as modifiers and does not know the emulator
// damage shield line.
func TestLiveIgnoresRatquestShapes(t *testing.T) {
	got, _ := Live.ParseLine("[Wed Dec 09 14:23:58 2026] Flow hit an elemental warrior for 355 points of non-melee damage. (Press the Attack)")
	if got.Type != model.Proc || got.Spell != "" {
		t.Errorf("live read the bracket as a spell: %+v", got)
	}
	got, _ = Live.ParseLine("[Wed Dec 09 14:30:00 2026] Lava sears your skin.  You have taken 387 points of damage.")
	if got.Type != model.Unknown {
		t.Errorf("live parsed an emulator line: %+v", got)
	}
}

func TestLookup(t *testing.T) {
	for _, tc := range []struct{ id, server, want string }{
		{"", "ratquest", "ratquest-emu"},
		{"auto", "RatQuest", "ratquest-emu"},
		{"", "aradune", "live"},
		{"live", "ratquest", "live"},
		{"ratquest-emu", "aradune", "ratquest-emu"},
	} {
		p, err := Lookup(tc.id, tc.server)
		if err != nil || p.ID != tc.want {
			t.Errorf("Lookup(%q, %q) = %v, %v; want %s", tc.id, tc.server, p, err, tc.want)
		}
	}
	if _, err := Lookup("nope", ""); err == nil {
		t.Error("unknown id accepted")
	}
}
