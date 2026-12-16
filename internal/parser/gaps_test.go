package parser

import (
	"testing"

	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// gapCases are real lines from the 2023 sample log that the C# parsers lost
// or stored without an amount (migration plan, section 2.6), plus new shapes.
var gapCases = []struct {
	line string
	want model.Event
}{
	// Damage shield swallowed by the "X is Y." catch-all.
	{"[Tue Aug 15 21:41:03 2023] Stormfur`s pet is pierced by Thornbustle's thorns for 1200 points of non-melee damage.",
		model.Event{Type: model.DamageShield, Source: "Thornbustle", Target: "Stormfur`s pet", Verb: "pierced", Spell: "thorns", DamageType: "non-melee", Amount: 1200}},
	// Hyphenated target.
	{"[Tue Aug 15 21:41:03 2023] Terris-Thule is burned by Ixolotl's flames for 320 points of non-melee damage.",
		model.Event{Type: model.DamageShield, Source: "Ixolotl", Target: "Terris-Thule", Verb: "burned", Spell: "flames", DamageType: "non-melee", Amount: 320}},
	{"[Tue Aug 15 21:41:03 2023] A stonefist master is tormented by YOUR frost for 382 points of non-melee damage.",
		model.Event{Type: model.DamageShield, Source: "You", Target: "A stonefist master", Verb: "tormented", Spell: "frost", DamageType: "non-melee", Amount: 382}},
	{"[Tue Aug 15 21:41:03 2023] An aquadervish's mind burns from Janny's feedback for 500 points of non-melee damage.",
		model.Event{Type: model.DamageShield, Source: "Janny", Target: "An aquadervish", Verb: "mind burns", Spell: "feedback", DamageType: "non-melee", Amount: 500}},
	// Singular "point".
	{"[Tue Aug 15 21:41:03 2023] Neeltje`s pet bites Terris-Thule for 1 point of damage.",
		model.Event{Type: model.Melee, Source: "Neeltje`s pet", Target: "Terris-Thule", Verb: "bites", Amount: 1}},
	// Heal with no healer named.
	{"[Tue Aug 15 21:41:03 2023] Eldersongs has been healed for 354 hit points by Aura of Renewal Effect II.",
		model.Event{Type: model.Heal, Target: "Eldersongs", Verb: "healed", Spell: "Aura of Renewal Effect II", Amount: 354, Intended: 354}},
	{"[Tue Aug 15 21:41:03 2023] Kolovrat has been healed for 1200 (4500) hit points by Aura of Renewal Effect II. (Critical)",
		model.Event{Type: model.Heal, Target: "Kolovrat", Verb: "healed", Spell: "Aura of Renewal Effect II", Amount: 1200, Intended: 4500, Overheal: 3300, Modifiers: []string{"Critical"}}},
	// Multi-word modifier block.
	{"[Tue Aug 15 21:41:03 2023] Zzer healed Wawa for 0 (31685) hit points by Earnest Light Rk. II. (Critical Twincast)",
		model.Event{Type: model.Heal, Source: "Zzer", Target: "Wawa", Verb: "healed", Spell: "Earnest Light Rk. II", Amount: 0, Intended: 31685, Overheal: 31685, Modifiers: []string{"Critical", "Twincast"}}},
	// Spell names with parentheses, NPC names with commas.
	{"[Tue Aug 15 21:41:03 2023] Fislibuk healed himself over time for 170 hit points by Blood Magic III (Dena).",
		model.Event{Type: model.HoT, Source: "Fislibuk", Target: "Fislibuk", Verb: "healed", Spell: "Blood Magic III (Dena)", Amount: 170, Intended: 170}},
	{"[Tue Aug 15 21:41:03 2023] Gregan, Overseer of the Sands hits Truffles for 12 points of damage.",
		model.Event{Type: model.Melee, Source: "Gregan, Overseer of the Sands", Target: "Truffles", Verb: "hits", Amount: 12}},
	// Negative actual heal (client quirk): keep the sign, overheal = B - A.
	{"[Tue Aug 15 21:41:03 2023] Bonerol healed Stormclaw over time for -778 (2328) hit points by Penumbra of Renewal Rk. II.",
		model.Event{Type: model.HoT, Source: "Bonerol", Target: "Stormclaw", Verb: "healed", Spell: "Penumbra of Renewal Rk. II", Amount: -778, Intended: 2328, Overheal: 3106}},
	{"[Tue Aug 15 21:41:03 2023] The gods have healed Raytank for 24000 points of damage.",
		model.Event{Type: model.Heal, Source: "The gods", Target: "Raytank", Verb: "healed", Amount: 24000, Intended: 24000}},
	// Unnamed source (boss emote damage).
	{"[Tue Aug 15 21:41:03 2023]   hit Fidel for 3244870 points of unresistable damage by Cazic's Flames.",
		model.Event{Type: model.SpellDamage, Target: "Fidel", Verb: "hit", Spell: "Cazic's Flames", DamageType: "unresistable", Amount: 3244870}},
	{"[Tue Aug 15 21:41:03 2023] You were hit by non-melee for 7 damage.",
		model.Event{Type: model.Proc, Target: "You", Verb: "hit", DamageType: "non-melee", Amount: 7}},
	// Hyphenated caster (boss timelines).
	{"[Tue Aug 15 21:41:03 2023] Cazic-Thule begins casting Fearful Awareness.",
		model.Event{Type: model.BeginCast, Source: "Cazic-Thule", Verb: "casting", Spell: "Fearful Awareness"}},
	{"[Tue Aug 15 21:41:03 2023] Shiner has been slain by Cazic-Thule!",
		model.Event{Type: model.Slain, Source: "Cazic-Thule", Target: "Shiner"}},
	{"[Tue Aug 15 21:41:03 2023] Khalshazar`s Mount died.",
		model.Event{Type: model.Slain, Target: "Khalshazar`s Mount"}},
	{"[Tue Aug 15 21:41:03 2023] Your Compel for Blood Rk. II spell is interrupted.",
		model.Event{Type: model.Interrupt, Source: "You", Verb: "interrupted", Spell: "Compel for Blood Rk. II"}},
	{"[Tue Aug 15 21:41:03 2023] Swann rolled a 50 on Pack of Woven Nightmares.",
		model.Event{Type: model.Roll, Source: "Swann", Item: "Pack of Woven Nightmares", Amount: 50}},
	{"[Tue Aug 15 21:41:03 2023] Julliette won the need roll on 1 item(s): Median Tangible Dream Fragment with a roll of 978.",
		model.Event{Type: model.Roll, Source: "Julliette", Verb: "won need", Item: "Median Tangible Dream Fragment", ItemQty: 1, Amount: 978}},
	{"[Tue Aug 15 21:41:03 2023] [ANONYMOUS] Stroma <Mage Empire> ",
		model.Event{Type: model.Who, Source: "Stroma", Item: "Mage Empire"}},
	{"[Tue Aug 15 21:41:03 2023] [125 Arch Mage] Stroma (Gnome) <Mage Empire>",
		model.Event{Type: model.Who, Source: "Stroma", Verb: "Arch Mage", Item: "Mage Empire", Amount: 125}},
	// Emulator (EQEmu) server shapes, from a 2026 custom-server log.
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
	// Heals.
	{"[Wed Dec 09 14:30:00 2026] Flow has healed herself for 438 points of damage. (Killing Spree)",
		model.Event{Type: model.Heal, Source: "Flow", Target: "Flow", Verb: "healed", Spell: "Killing Spree", Amount: 438, Intended: 438}},
	{"[Sun Dec 13 19:44:58 2026] Flow`s Doppelganger Azia (Owner: Flow) has healed Flow for 516 points of damage. (Healing Burst V)",
		model.Event{Type: model.Heal, Source: "Flow`s Doppelganger Azia (Owner: Flow)", Target: "Flow", Verb: "healed", Spell: "Healing Burst V", Amount: 516, Intended: 516}},
	{"[Wed Dec 09 14:30:00 2026] You have been healed for 193 points of damage.",
		model.Event{Type: model.Heal, Target: "You", Verb: "healed", Amount: 193, Intended: 193}},
	// Chat never matches combat shapes, even when it quotes one.
	{"[Tue Aug 15 21:41:03 2023] Nork tells the guild, 'Nork hits Terris-Thule for 9000 points of damage.'",
		model.Event{Type: model.Chat, Source: "Nork"}},
	{"[Tue Aug 15 21:41:03 2023] You told Nork, 'gz'",
		model.Event{Type: model.Chat, Source: "You"}},
	// Non-numeric spell landing text stays "affected"; text with digits never does.
	{"[Tue Aug 15 21:41:03 2023] Terris-Thule is struck by anger.",
		model.Event{Type: model.Affected, Source: "Terris-Thule", Spell: "struck by anger"}},
	{"[Tue Aug 15 21:41:03 2023] Bob is pierced by 3 arrows.",
		model.Event{Type: model.Unknown}},
}

func TestGapCases(t *testing.T) {
	for _, tc := range gapCases {
		got, err := ParseLine(tc.line)
		if err != nil {
			t.Errorf("%s: %v", tc.line, err)
			continue
		}
		checkEvent(t, tc.line, got, tc.want)
	}
}

// Amount-bearing events must say so even when the amount is 0.
func TestHasAmount(t *testing.T) {
	got, _ := ParseLine("[Mon Feb 07 21:36:36 2022] Swann healed herself for 0 (157) hit points.")
	if !got.HasAmount {
		t.Error("HasAmount = false for a 0-amount heal")
	}
	got, _ = ParseLine("[Mon Feb 07 21:36:36 2022] Simon begins casting Force Shield.")
	if got.HasAmount {
		t.Error("HasAmount = true for begin_cast")
	}
}

func TestModifiers(t *testing.T) {
	for in, want := range map[string]int{
		"Critical":                       1,
		"Critical Twincast":              2,
		"Strikethrough Double Bow Shot":  2,
		"Riposte Strikethrough Critical": 3,
		"Wild Rampage":                   1,
	} {
		if got := parseModifiers(in); len(got) != want {
			t.Errorf("parseModifiers(%q) = %q", in, got)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, tc := range legacyCases {
		f.Add(tc.line)
	}
	f.Fuzz(func(t *testing.T, line string) {
		_, _ = ParseLine(line) // must not panic
	})
}
