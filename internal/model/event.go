// Package model defines the typed combat event produced by the parser.
package model

import "time"

// EventType classifies a parsed log line. Values are stable strings because
// they are written to Parquet and used in queries.
type EventType string

const (
	Melee        EventType = "melee"         // X slashes Y for N points of damage.
	SpellDamage  EventType = "spell_damage"  // X hit Y for N points of fire damage by Spell.
	Proc         EventType = "proc"          // X hit Y for N points of non-melee damage.
	DamageShield EventType = "damage_shield" // Y is pierced by X's thorns for N points of non-melee damage.
	DoT          EventType = "dot"           // Y has taken N damage from Spell by X.
	Miss         EventType = "miss"          // X tries to hit Y, but Y dodges!
	Heal         EventType = "heal"          // X healed Y for A (B) hit points by Spell.
	HoT          EventType = "hot"           // X healed Y over time for A (B) hit points by Spell.
	Slain        EventType = "slain"         // Y has been slain by X!
	Resist       EventType = "resist"        // Y resisted your Spell!
	Interrupt    EventType = "interrupt"     // X's Spell spell is interrupted. / fizzles!
	BeginCast    EventType = "begin_cast"    // X begins casting Spell.
	Disc         EventType = "disc"          // X activates Spell.
	Cured        EventType = "cured"         // Y is cured of Spell by X.
	Loot         EventType = "loot"          // --X has looted a Item from Y.--  (Verb on Ratquest: LootInventory, ...; Amount = copper when sold)
	Money        EventType = "money"         // You receive N gold ... (Amount in copper, Verb MoneyCorpse, ...)
	Sold         EventType = "sold"          // You receive N gold from Merchant for the Item(s). (Target = merchant, Amount in copper)
	Roll         EventType = "roll"          // X rolled a N on Item.
	Raid         EventType = "raid"          // X joined the raid.
	Chat         EventType = "chat"          // X tells the guild, '...'
	Who          EventType = "who"           // [85 Cleric] X (Iksar) <Guild>  (/who output: Verb=class, Amount=level, Item=guild)
	Affected     EventType = "affected"      // X is <spell landing text>.
	Crit         EventType = "crit"          // emulator crit lines: "X performs an exceptional heal! (N)" (Verb heal, before the heal), "X scores a critical hit! (N)" (Verb melee, after the hit), "X delivers a critical blast! (N) (Spell)" (Verb spell, before the damage)
	Unknown      EventType = "unknown"       // nothing matched
)

// Self is the canonical name used for the log owner ("You", "YOU", "your").
// The enricher (phase 2) replaces it with the character name.
const Self = "You"

// Names for heals whose log line names no spell. Emulator servers log
// caster-less heals (melee lifetap, lifetap returns, damage shield heals,
// scripted heals) as "You have been healed for N points of damage.": the
// parser marks them UnnamedHeal and the enricher renames the ones that land
// right after your own melee hit MeleeLifetap.
const (
	UnnamedHeal  = "Unnamed heal"
	MeleeLifetap = "Melee lifetap"
)

// Verbs of Loot events on servers that log where a looted item went. Empty
// when the log only says it was looted.
const (
	LootInventory = "inventory"
	LootBank      = "bank"
	LootSold      = "sold"      // sold straight from the loot window
	LootDestroyed = "destroyed" // had no sell value
)

// Verbs of Money events.
const (
	MoneyCorpse   = "corpse"
	MoneySplit    = "split"    // a group's share of a corpse
	MoneyReceived = "received" // no reason logged, e.g. a quest reward
)

// Event is one parsed log line. Fields that do not apply to a type are empty.
// The parser fills the line-level fields; the enricher fills identity,
// self/pet/player flags and combat ids.
type Event struct {
	LogID     string `json:"log_id,omitempty"`
	LineNo    int64  `json:"line_no,omitempty"` // 1-based; (LogID, LineNo) is the event id
	Character string `json:"character,omitempty"`
	Server    string `json:"server,omitempty"`

	TS   time.Time `json:"ts"`
	Type EventType `json:"type"`

	Source     string `json:"source,omitempty"` // acting actor; empty when the log does not say
	Target     string `json:"target,omitempty"`
	Verb       string `json:"verb,omitempty"`        // slashes, healed, tries to hit -> "hit", joined, ...
	Spell      string `json:"spell,omitempty"`       // spell, skill, disc, damage shield kind ("thorns")
	DamageType string `json:"damage_type,omitempty"` // fire, non-melee, ... ("" = plain melee)

	// Amount is damage dealt or the actual (effective) heal. For heals of the
	// form "for A (B)", Amount=A, Intended=B and Overheal=B-A. Without the
	// parenthesised value Intended=Amount and Overheal=0.
	Amount    int64 `json:"amount,omitempty"`
	Intended  int64 `json:"intended,omitempty"`
	Overheal  int64 `json:"overheal,omitempty"`
	HasAmount bool  `json:"-"`

	Outcome   string   `json:"outcome,omitempty"`   // miss outcome: miss, dodge, parry, block, riposte, absorb, invulnerable, other
	Modifiers []string `json:"modifiers,omitempty"` // Critical, Flurry, Twincast, Wild Rampage, ...

	Item    string `json:"item,omitempty"`
	ItemQty int64  `json:"item_qty,omitempty"`

	// Set by the enricher.
	SourceOwner    string `json:"source_owner,omitempty"` // pet/warder/familiar owner, else = Source
	SourceIsPlayer bool   `json:"source_is_player,omitempty"`
	TargetIsPlayer bool   `json:"target_is_player,omitempty"`
	SourceIsSelf   bool   `json:"source_is_self,omitempty"`
	TargetIsSelf   bool   `json:"target_is_self,omitempty"`
	CombatID       int64  `json:"combat_id,omitempty"`    // 0 = not part of a fight; else LineNo of the fight's first event
	EncounterID    int64  `json:"encounter_id,omitempty"` // 0 = outside any encounter; else LineNo of its first event

	Raw string `json:"-"` // the body text (without timestamp)
}

// IsDamage reports whether the event deals damage (starts or extends a fight).
func (e *Event) IsDamage() bool {
	switch e.Type {
	case Melee, SpellDamage, Proc, DamageShield, DoT:
		return true
	}
	return false
}

// IsHeal reports whether the event is a direct heal or heal over time.
func (e *Event) IsHeal() bool { return e.Type == Heal || e.Type == HoT }
