// Package enrich adds identity, self/pet/player flags and combat
// segmentation to parsed events. It is stateful and must see events in log
// order from a single goroutine.
package enrich

import (
	"sort"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// Config for one log file.
type Config struct {
	LogID, Character, Server string
	// CombatGap ends a fight after this long without damage involving its
	// enemy (default 15 s, as in the old settings.json).
	CombatGap time.Duration
	Roster    []Player
	// CritAfterHit: the log puts melee crits on their own line after the
	// hit (emulator servers), so each melee hit waits for the next line
	// before it goes to the sink.
	CritAfterHit bool
}

// Combat is one fight: damage between the friendly side and one enemy name.
type Combat struct {
	LogID        string    `json:"log_id"`
	CombatID     int64     `json:"combat_id"`
	EncounterID  int64     `json:"encounter_id"`
	Enemy        string    `json:"enemy"`
	Start        time.Time `json:"start_ts"`
	End          time.Time `json:"end_ts"`
	DurationS    int64     `json:"duration_s"`   // inclusive seconds, at least 1
	DamageDealt  int64     `json:"damage_dealt"` // to the enemy
	DamageTaken  int64     `json:"damage_taken"` // by the friendly side from the enemy
	Killed       bool      `json:"killed"`
	Participants []string  `json:"participants"` // owners that damaged the enemy
	EndReason    string    `json:"end_reason"`   // slain, gap, eof
}

// Encounter is a run of overlapping fights; it ends when no fight is active.
type Encounter struct {
	LogID        string    `json:"log_id"`
	EncounterID  int64     `json:"encounter_id"`
	Start        time.Time `json:"start_ts"`
	End          time.Time `json:"end_ts"`
	DurationS    int64     `json:"duration_s"`
	Enemies      []string  `json:"enemies"`
	PrimaryEnemy string    `json:"primary_enemy"` // most damage dealt to
	DamageDealt  int64     `json:"damage_dealt"`
	DamageTaken  int64     `json:"damage_taken"`
	Healing      int64     `json:"healing"` // effective
	Overheal     int64     `json:"overheal"`
	Kills        int       `json:"kills"`
	CombatIDs    []int64   `json:"combat_ids"`
}

// Sink receives enricher output, in order.
type Sink interface {
	Event(*model.Event) error
	CombatStart(*Combat) error
	CombatEnd(*Combat) error
	EncounterEnd(*Encounter) error
}

// Enricher holds per-log state.
type Enricher struct {
	cfg     Config
	sink    Sink
	players map[string]*Player // known player characters (not pets)
	fights  map[string]*Combat // active fights by enemy name
	enc     *Encounter
	encDmg  map[string]int64
	lastTS  time.Time
	// enemyHits counts damage events per enemy name; names seen as enemies
	// at least hostileMin times are never learned as players through heals.
	enemyHits map[string]int
	// selfMelee is the time of the log owner's latest melee hit, to name
	// the unnamed heals that melee lifetap gives.
	selfMelee time.Time
	// critHeals holds "X performs an exceptional heal! (N)" by healer until
	// X's heal in the same second.
	critHeals map[string]*model.Event
	// critSpells holds "X delivers a critical blast! (N) (Spell)" by caster
	// until X's damage with that spell in the same second.
	critSpells map[string]*model.Event
	hold       *holdSink // wraps the sink given to New
}

// New returns an enricher writing to sink.
func New(cfg Config, sink Sink) *Enricher {
	if cfg.CombatGap <= 0 {
		cfg.CombatGap = 15 * time.Second
	}
	hold := &holdSink{next: sink, off: !cfg.CritAfterHit}
	e := &Enricher{cfg: cfg, sink: hold, hold: hold, players: map[string]*Player{}, fights: map[string]*Combat{}, enemyHits: map[string]int{}, critHeals: map[string]*model.Event{}, critSpells: map[string]*model.Event{}}
	for i := range cfg.Roster {
		p := cfg.Roster[i]
		e.players[p.Name] = &p
	}
	if cfg.Character != "" {
		e.addPlayer(cfg.Character, "self")
	}
	return e
}

// Players returns the players known so far, sorted by name.
func (e *Enricher) Players() []Player {
	out := make([]Player, 0, len(e.players))
	for _, p := range e.players {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (e *Enricher) addPlayer(name, source string) {
	if name == "" || !isPlayerName(name) {
		return
	}
	if _, ok := e.players[name]; !ok {
		e.players[name] = &Player{Name: name, Source: source}
	}
}

// friendly: a known player or a pet of one.
func (e *Enricher) friendly(name string) bool {
	if _, ok := e.players[name]; ok {
		return true
	}
	if o := PetOwner(name); o != "" {
		_, ok := e.players[o]
		return ok
	}
	return false
}

// canonical undoes sentence-start capitalisation of generic NPC names, so
// "An enchanted unicorn hits" and "... hits an enchanted unicorn" are one
// actor. Proper names ("The Sandman", "A`zar") are left alone.
func canonical(name string) string {
	if strings.HasPrefix(name, "A ") || strings.HasPrefix(name, "An ") {
		return strings.ToLower(name[:1]) + name[1:]
	}
	return name
}

func (e *Enricher) resolveSelf(name string) (string, bool) {
	name = canonical(name)
	if name == model.Self && e.cfg.Character != "" {
		return e.cfg.Character, true
	}
	return name, name == model.Self || (name != "" && name == e.cfg.Character)
}

// Process enriches one event and forwards it (and any combat records it
// closes or opens) to the sink.
func (e *Enricher) Process(ev *model.Event) error {
	ev.LogID, ev.Character, ev.Server = e.cfg.LogID, e.cfg.Character, e.cfg.Server
	ev.Source, ev.SourceIsSelf = e.resolveSelf(ev.Source)
	ev.Target, ev.TargetIsSelf = e.resolveSelf(ev.Target)
	ev.SourceOwner = ev.Source
	if o := PetOwner(ev.Source); o != "" {
		ev.SourceOwner, _ = e.resolveSelf(o)
	}
	e.nameHeal(ev)
	e.learn(ev)
	_, ev.SourceIsPlayer = e.players[ev.Source]
	_, ev.TargetIsPlayer = e.players[ev.Target]

	if ev.Type == model.Unknown || ev.Type == model.Chat || ev.Type == model.Who {
		// Not combat; never touches fight state or timing.
		return e.sink.Event(ev)
	}
	if err := e.expire(ev.TS); err != nil {
		return err
	}
	e.lastTS = ev.TS
	if err := e.segment(ev); err != nil {
		return err
	}
	if err := e.sink.Event(ev); err != nil {
		return err
	}
	if ev.Type == model.Slain {
		if c, ok := e.fights[ev.Target]; ok {
			c.Killed = true
			return e.endFight(c, "slain")
		}
	}
	return nil
}

// nameHeal names the log owner's unnamed heals: one in the same second as
// their own melee hit is melee lifetap (the server heals for a share of the
// hit, logged right after it).
//
// A heal right after its healer's "exceptional heal! (N)" line in the same
// second is a crit: it gets the Critical modifier, and N (the full heal) as
// the intended amount, so the rest is overheal.
//
// A melee "scores a critical hit! (N)" line marks the hit before it.
func (e *Enricher) nameHeal(ev *model.Event) {
	if ev.Type == model.Crit && ev.Verb == "melee" {
		e.hold.markCrit(ev)
	}
	e.markSpellCrit(ev)
	if ev.Type == model.Crit && ev.Verb == "heal" {
		c := *ev
		e.critHeals[ev.Source] = &c
	}
	// Caster-less heals (lifetap) are never what the crit line announced.
	if ev.IsHeal() && ev.Spell != model.UnnamedHeal {
		if c := e.critHeals[ev.Source]; c != nil {
			delete(e.critHeals, ev.Source)
			if c.TS.Equal(ev.TS) && ev.Amount <= c.Amount && !contains(ev.Modifiers, "Critical") {
				ev.Modifiers = append(ev.Modifiers, "Critical")
				if c.Amount > ev.Intended {
					ev.Intended, ev.Overheal = c.Amount, c.Amount-ev.Amount
				}
			}
		}
	}
	switch {
	case ev.Type == model.Melee && ev.SourceIsSelf && ev.Amount > 0:
		e.selfMelee = ev.TS
	case ev.Spell == model.UnnamedHeal && ev.TargetIsSelf && !e.selfMelee.IsZero() && ev.TS.Equal(e.selfMelee):
		ev.Spell = model.MeleeLifetap
	}
}

// learn grows the player set from what the log shows.
func (e *Enricher) learn(ev *model.Event) {
	switch ev.Type {
	case model.Raid:
		e.addPlayer(ev.Source, "raid")
	case model.Who:
		e.addPlayer(ev.Source, "who")
		if p, ok := e.players[ev.Source]; ok && ev.Verb != "" {
			p.Class, p.Level = ev.Verb, int(ev.Amount)
		}
	case model.Chat:
		// Guild, raid and group channels are players; "told you" is often a vendor.
		if strings.Contains(ev.Raw, " tells the guild, ") || strings.Contains(ev.Raw, " tells the raid, ") ||
			strings.Contains(ev.Raw, " tells the group, ") {
			e.addPlayer(ev.Source, "chat")
		}
	case model.Heal, model.HoT:
		// A known friendly healing someone, or being healed by someone,
		// makes the other side friendly too. NPC self-heals ("itself") and
		// sourceless heals teach nothing.
		if ev.Source == "" || ev.Source == ev.Target || ev.Source == "The gods" {
			return
		}
		if e.friendly(ev.Source) && PetOwner(ev.Target) == "" && e.mayBeFriendly(ev.Target) {
			e.addPlayer(ev.Target, "heal")
		} else if e.friendly(ev.Target) && PetOwner(ev.Source) == "" && e.mayBeFriendly(ev.Source) {
			e.addPlayer(ev.Source, "heal")
		}
	}
}

// mayBeFriendly: some damage spells log as heals on the enemy, so a name
// that is being fought is not made a player by a heal.
func (e *Enricher) mayBeFriendly(name string) bool {
	_, fighting := e.fights[name]
	return !fighting && e.enemyHits[name] < hostileMin
}

// enemyOf picks the hostile side of a damage or miss event.
func (e *Enricher) enemyOf(ev *model.Event) string {
	sf, tf := e.friendly(ev.Source), e.friendly(ev.Target)
	switch {
	case tf && !sf:
		return ev.Source // may be "" for unattributed damage
	case sf && tf:
		return "" // friendly fire / charm: no fight
	default:
		return ev.Target
	}
}

func (e *Enricher) segment(ev *model.Event) error {
	damage := ev.IsDamage()
	if damage || ev.Type == model.Miss {
		enemy := e.enemyOf(ev)
		if enemy != "" && damage {
			e.enemyHits[enemy]++
		}
		if enemy == "" && damage && ev.Source == "" && e.friendly(ev.Target) {
			// Damage on a friendly with no attacker named (emulator servers:
			// "Lava sears your skin.  You have taken N points of damage.")
			// belongs to the fight that is going on, not to a new one. The
			// source stays empty: the log does not say which enemy it was.
			// It does not keep the fight going (a lingering DoT would).
			if c := e.latestFight(); c != nil {
				ev.CombatID = c.CombatID
				c.DamageTaken += ev.Amount
			}
		}
		if enemy != "" {
			c, ok := e.fights[enemy]
			if !ok && damage {
				c = e.startFight(enemy, ev)
				if err := e.sink.CombatStart(c); err != nil {
					return err
				}
				ok = true
			}
			if ok {
				c.End = ev.TS
				ev.CombatID = c.CombatID
				if damage {
					if enemy == ev.Target {
						c.DamageDealt += ev.Amount
						e.encDmg[enemy] += ev.Amount
						if ev.SourceOwner != "" && !contains(c.Participants, ev.SourceOwner) {
							c.Participants = append(c.Participants, ev.SourceOwner)
						}
					} else {
						c.DamageTaken += ev.Amount
					}
				}
			}
		}
	}
	if e.enc != nil {
		ev.EncounterID = e.enc.EncounterID
		if ev.IsHeal() {
			e.enc.Healing += ev.Amount
			e.enc.Overheal += ev.Overheal
		}
	}
	if ev.Type == model.Slain {
		if c, ok := e.fights[ev.Target]; ok {
			ev.CombatID = c.CombatID
		}
	}
	return nil
}

// latestFight is the active fight that saw action last (nil when none).
func (e *Enricher) latestFight() *Combat {
	var best *Combat
	for _, c := range e.fights {
		if best == nil || c.End.After(best.End) || c.End.Equal(best.End) && c.CombatID > best.CombatID {
			best = c
		}
	}
	return best
}

func (e *Enricher) startFight(enemy string, ev *model.Event) *Combat {
	if e.enc == nil {
		e.enc = &Encounter{LogID: e.cfg.LogID, EncounterID: ev.LineNo, Start: ev.TS}
		e.encDmg = map[string]int64{}
	}
	c := &Combat{LogID: e.cfg.LogID, CombatID: ev.LineNo, EncounterID: e.enc.EncounterID,
		Enemy: enemy, Start: ev.TS, End: ev.TS, Participants: []string{}}
	e.fights[enemy] = c
	if !contains(e.enc.Enemies, enemy) {
		e.enc.Enemies = append(e.enc.Enemies, enemy)
	}
	e.enc.CombatIDs = append(e.enc.CombatIDs, c.CombatID)
	return c
}

func (e *Enricher) endFight(c *Combat, reason string) error {
	delete(e.fights, c.Enemy)
	c.EndReason = reason
	c.DurationS = durationS(c.Start, c.End)
	sort.Strings(c.Participants)
	if enc := e.enc; enc != nil {
		if c.End.After(enc.End) {
			enc.End = c.End
		}
		enc.DamageDealt += c.DamageDealt
		enc.DamageTaken += c.DamageTaken
		if c.Killed {
			enc.Kills++
		}
	}
	if err := e.sink.CombatEnd(c); err != nil {
		return err
	}
	if len(e.fights) == 0 && e.enc != nil {
		enc := e.enc
		e.enc = nil
		enc.DurationS = durationS(enc.Start, enc.End)
		var best int64 = -1
		for _, name := range enc.Enemies {
			if d := e.encDmg[name]; d > best {
				best, enc.PrimaryEnemy = d, name
			}
		}
		return e.sink.EncounterEnd(enc)
	}
	return nil
}

// expire ends fights whose enemy has not been in a damage event for longer
// than the gap, as seen from time now.
func (e *Enricher) expire(now time.Time) error {
	if len(e.fights) == 0 {
		return nil
	}
	var done []*Combat
	for _, c := range e.fights {
		if now.Sub(c.End) > e.cfg.CombatGap {
			done = append(done, c)
		}
	}
	sort.Slice(done, func(i, j int) bool { return done[i].CombatID < done[j].CombatID })
	for _, c := range done {
		if err := e.endFight(c, "gap"); err != nil {
			return err
		}
	}
	return nil
}

// Idle is called while following a log that has gone quiet. now is the
// current wall-clock time as a floating local time (see logline); fights
// idle for longer than the gap are closed.
func (e *Enricher) Idle(now time.Time) error {
	if now.Before(e.lastTS) {
		now = e.lastTS
	}
	if err := e.expire(now); err != nil {
		return err
	}
	return e.Flush()
}

// Close ends all open fights (end of input, or the log was reset).
func (e *Enricher) Close() error {
	if err := e.Flush(); err != nil {
		return err
	}
	var open []*Combat
	for _, c := range e.fights {
		open = append(open, c)
	}
	sort.Slice(open, func(i, j int) bool { return open[i].CombatID < open[j].CombatID })
	for _, c := range open {
		if err := e.endFight(c, "eof"); err != nil {
			return err
		}
	}
	return nil
}

// Reset starts a new log identity (file truncated or replaced); open fights
// are closed first. Known players are kept.
func (e *Enricher) Reset(logID string) error {
	if err := e.Close(); err != nil {
		return err
	}
	e.cfg.LogID = logID
	e.lastTS = time.Time{}
	e.selfMelee = time.Time{}
	clear(e.critHeals)
	clear(e.critSpells)
	return nil
}

func durationS(a, b time.Time) int64 { return int64(b.Sub(a)/time.Second) + 1 }

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
