// Package live keeps realtime metrics from the enriched event stream and
// publishes snapshots to browsers over Server-Sent Events. It never queries
// DuckDB; the numbers follow the definitions in internal/metrics.
package live

import (
	"sort"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/metrics"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// RollingWindow is the span of the rolling DPS.
const RollingWindow = 10 * time.Second

const (
	maxRows      = 50 // per ranked list in a snapshot
	maxHistory   = 30 // finished encounters kept for the session list
	maxFeed      = 30 // feed items kept
	maxSpellRows = 30
)

// actor accumulates one actor's numbers in one scope.
type actor struct {
	damage, taken, healing, overheal int64
	isPlayer                         bool
	buckets                          map[int64]int64 // unix second -> damage, for rolling DPS
}

type scope struct {
	actors map[string]*actor
	spells map[[2]string]*[2]int64 // {healer, spell} -> {effective, overheal}
}

func newScope() *scope {
	return &scope{actors: map[string]*actor{}, spells: map[[2]string]*[2]int64{}}
}

func (s *scope) get(name string) *actor {
	a := s.actors[name]
	if a == nil {
		a = &actor{buckets: map[int64]int64{}}
		s.actors[name] = a
	}
	return a
}

type fight struct {
	id       int64
	enemy    string
	damage   int64
	killed   bool
	active   bool
	start    time.Time
	lastSeen time.Time
}

type encounter struct {
	id         int64
	start, end time.Time
	active     bool
	fights     []*fight
	byID       map[int64]*fight
	scope      *scope
	kills      int
}

// Aggregator is an enrich.Sink. Process events from one goroutine;
// Snapshot may be called from any goroutine.
type Aggregator struct {
	mu        sync.Mutex
	enc       *encounter // current or last encounter
	session   *scope
	history   []EncounterSummary
	feed      []FeedItem
	lastTS    time.Time // newest log timestamp seen
	lastWall  time.Time // wall clock when lastTS was seen
	lines     int64
	unknown   int64
	sessionAt time.Time
	wall      func() time.Time
	clock     func() time.Time // log-time clock (replay); nil = lastTS + wall time since
}

// SetClock makes the aggregator use clock as the log-time "now" for rolling
// windows and fight timers (a replay runs on its own clock).
func (a *Aggregator) SetClock(clock func() time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.clock = clock
}

// InFight reports whether an encounter is going on.
func (a *Aggregator) InFight() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.enc != nil && a.enc.active
}

// NewAggregator returns an empty aggregator.
func NewAggregator() *Aggregator {
	return &Aggregator{session: newScope(), wall: time.Now}
}

// Event implements enrich.Sink.
func (a *Aggregator) Event(ev *model.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lines++
	if ev.Type == model.Unknown {
		a.unknown++
		return nil
	}
	if !ev.TS.IsZero() {
		if a.sessionAt.IsZero() {
			a.sessionAt = ev.TS
		}
		if !ev.TS.Before(a.lastTS) {
			a.lastTS = ev.TS
		}
		a.lastWall = a.wall()
	}
	e := a.enc
	if e != nil && e.active && ev.EncounterID == e.id {
		if f := e.byID[ev.CombatID]; f != nil {
			switch {
			case metrics.IsDamageDone(ev, f.enemy):
				owner := ev.SourceOwner
				for _, sc := range []*scope{e.scope, a.session} {
					ac := sc.get(owner)
					ac.damage += ev.Amount
					ac.isPlayer = ac.isPlayer || ev.SourceIsPlayer || owner != ev.Source
					ac.buckets[ev.TS.Unix()] += ev.Amount
				}
				f.damage += ev.Amount
				f.lastSeen = ev.TS
			case metrics.IsDamageTaken(ev, f.enemy):
				for _, sc := range []*scope{e.scope, a.session} {
					ac := sc.get(ev.Target)
					ac.taken += ev.Amount
					ac.isPlayer = ac.isPlayer || ev.TargetIsPlayer
				}
				f.lastSeen = ev.TS
			}
		}
		if metrics.IsHealing(ev) {
			for _, sc := range []*scope{e.scope, a.session} {
				ac := sc.get(ev.SourceOwner)
				ac.healing += ev.Amount
				ac.overheal += ev.Overheal
				ac.isPlayer = ac.isPlayer || ev.SourceIsPlayer
				k := [2]string{ev.SourceOwner, ev.Spell}
				v := sc.spells[k]
				if v == nil {
					v = &[2]int64{}
					sc.spells[k] = v
				}
				v[0] += ev.Amount
				v[1] += ev.Overheal
			}
		}
		if ev.TS.After(e.end) {
			e.end = ev.TS
		}
	}
	if ev.Type == model.Slain {
		item := FeedItem{TS: ev.TS, Kind: "kill", Text: ev.Raw, Actor: ev.Target}
		switch {
		case ev.TargetIsPlayer || ev.TargetIsSelf:
			item.Kind = "death"
		case enrich.PetOwner(ev.Target) != "":
			item.Kind = "pet_death"
		}
		a.feed = append(a.feed, item)
		if len(a.feed) > maxFeed {
			a.feed = a.feed[len(a.feed)-maxFeed:]
		}
	}
	return nil
}

// CombatStart implements enrich.Sink.
func (a *Aggregator) CombatStart(c *enrich.Combat) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.enc == nil || !a.enc.active || a.enc.id != c.EncounterID {
		a.enc = &encounter{id: c.EncounterID, start: c.Start, end: c.Start, active: true,
			byID: map[int64]*fight{}, scope: newScope()}
	}
	f := &fight{id: c.CombatID, enemy: c.Enemy, active: true, start: c.Start, lastSeen: c.Start}
	a.enc.fights = append(a.enc.fights, f)
	a.enc.byID[c.CombatID] = f
	return nil
}

// CombatEnd implements enrich.Sink.
func (a *Aggregator) CombatEnd(c *enrich.Combat) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.enc != nil {
		if f := a.enc.byID[c.CombatID]; f != nil {
			f.active, f.killed = false, c.Killed
			if c.Killed {
				a.enc.kills++
			}
		}
	}
	return nil
}

// EncounterEnd implements enrich.Sink.
func (a *Aggregator) EncounterEnd(e *enrich.Encounter) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.enc != nil && a.enc.id == e.EncounterID {
		a.enc.active = false
		a.enc.end = e.End
		a.history = append(a.history, a.summary(a.enc, e))
		if len(a.history) > maxHistory {
			a.history = a.history[len(a.history)-maxHistory:]
		}
	}
	return nil
}

func (a *Aggregator) summary(enc *encounter, e *enrich.Encounter) EncounterSummary {
	s := EncounterSummary{ID: e.EncounterID, LogID: e.LogID, Start: e.Start, DurationS: e.DurationS,
		PrimaryEnemy: e.PrimaryEnemy, DamageDealt: e.DamageDealt, Healing: e.Healing, Overheal: e.Overheal, Kills: e.Kills}
	s.Damage = ranked(enc.scope, e.DurationS, func(x *actor) int64 { return x.damage }, 0)
	s.HealingByActor = rankedHeal(enc.scope, e.DurationS, 0)
	s.Taken = ranked(enc.scope, e.DurationS, func(x *actor) int64 { return x.taken }, 0)
	return s
}

// History returns finished encounters, oldest first (the per-actor
// numbers in them are final).
func (a *Aggregator) History() []EncounterSummary {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]EncounterSummary(nil), a.history...)
}

// refNow is the log time used for rolling windows: the newest log time plus
// the wall-clock time since it was seen, so a quiet log decays to zero
// while a fast replay of an old log still works.
func (a *Aggregator) refNow() time.Time {
	if a.clock != nil {
		return a.clock()
	}
	if a.lastTS.IsZero() {
		return a.lastTS
	}
	return a.lastTS.Add(a.wall().Sub(a.lastWall))
}

// Snapshot returns the current state.
func (a *Aggregator) Snapshot() Snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.refNow()
	snap := Snapshot{LogTime: now, Lines: a.lines, Unknown: a.unknown, Feed: append([]FeedItem(nil), a.feed...)}
	if e := a.enc; e != nil {
		dur := int64(e.end.Sub(e.start)/time.Second) + 1
		if e.active {
			if d := int64(now.Sub(e.start)/time.Second) + 1; d > dur {
				dur = d
			}
		}
		cur := &Current{ID: e.id, Active: e.active, Start: e.start, DurationS: dur, Kills: e.kills}
		var best int64 = -1
		for _, f := range e.fights {
			cur.Enemies = append(cur.Enemies, EnemyState{Name: f.enemy, Damage: f.damage, Killed: f.killed, Active: f.active})
			cur.TotalDamage += f.damage
			if f.damage > best {
				best, cur.PrimaryEnemy = f.damage, f.enemy
			}
		}
		cur.Damage = ranked(e.scope, dur, func(x *actor) int64 { return x.damage }, maxRows)
		if e.active {
			cutoff := now.Add(-RollingWindow).Unix()
			for i := range cur.Damage {
				var sum int64
				for sec, v := range e.scope.actors[cur.Damage[i].Actor].buckets {
					if sec > cutoff && sec <= now.Unix() {
						sum += v
					}
				}
				cur.Damage[i].Rolling = metrics.Rate(sum, int64(RollingWindow/time.Second))
			}
		}
		cur.Series = series(e, dur, cur.Damage)
		cur.Taken = ranked(e.scope, dur, func(x *actor) int64 { return x.taken }, maxRows)
		cur.Healing = rankedHeal(e.scope, dur, maxRows)
		cur.Spells = spells(e.scope)
		for _, ac := range e.scope.actors {
			cur.TotalHealing += ac.healing
			cur.TotalOverheal += ac.overheal
		}
		snap.Encounter = cur
	}
	sdur := int64(1)
	if !a.sessionAt.IsZero() {
		sdur = int64(a.lastTS.Sub(a.sessionAt)/time.Second) + 1
	}
	snap.Session = &SessionTotals{Damage: ranked(a.session, sdur, func(x *actor) int64 { return x.damage }, maxRows),
		Healing: rankedHeal(a.session, sdur, maxRows), Taken: ranked(a.session, sdur, func(x *actor) int64 { return x.taken }, maxRows)}
	for i := len(a.history) - 1; i >= 0; i-- {
		h := a.history[i]
		h.Damage, h.HealingByActor, h.Taken = nil, nil, nil
		snap.Recent = append(snap.Recent, h)
	}
	return snap
}

func ranked(s *scope, dur int64, val func(*actor) int64, limit int) []Row {
	var out []Row
	for name, ac := range s.actors {
		if v := val(ac); v != 0 {
			out = append(out, Row{Actor: name, Total: v, Rate: metrics.Rate(v, dur), IsPlayer: ac.isPlayer})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		return out[i].Actor < out[j].Actor
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func rankedHeal(s *scope, dur int64, limit int) []Row {
	var out []Row
	for name, ac := range s.actors {
		if ac.healing != 0 || ac.overheal != 0 {
			out = append(out, Row{Actor: name, Total: ac.healing, Overheal: ac.overheal, Rate: metrics.Rate(ac.healing, dur), IsPlayer: ac.isPlayer})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		return out[i].Actor < out[j].Actor
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func spells(s *scope) []SpellRow {
	var out []SpellRow
	for k, v := range s.spells {
		out = append(out, SpellRow{Actor: k[0], Spell: k[1], Total: v[0], Overheal: v[1]})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		return out[i].Actor+out[i].Spell < out[j].Actor+out[j].Spell
	})
	if len(out) > maxSpellRows {
		out = out[:maxSpellRows]
	}
	return out
}

// maxSeriesActors and maxSeriesPoints bound the DPS chart data.
const (
	maxSeriesActors = 8
	maxSeriesPoints = 240
)

// series returns DPS over time for the encounter: the raid total and the
// top actors, in buckets of Step seconds so there are at most
// maxSeriesPoints points.
func series(e *encounter, dur int64, top []Row) *Series {
	step := (dur + maxSeriesPoints - 1) / maxSeriesPoints
	if step < 1 {
		step = 1
	}
	n := (dur + step - 1) / step
	start := e.start.Unix()
	s := &Series{Start: e.start, Step: step, Raid: make([]float64, n)}
	bucket := func(buckets map[int64]int64, out []float64) {
		for sec, v := range buckets {
			if i := (sec - start) / step; i >= 0 && i < n {
				out[i] += float64(v)
			}
		}
	}
	for _, ac := range e.scope.actors {
		bucket(ac.buckets, s.Raid)
	}
	for i := 0; i < len(top) && i < maxSeriesActors; i++ {
		pts := make([]float64, n)
		bucket(e.scope.actors[top[i].Actor].buckets, pts)
		for j := range pts {
			pts[j] /= float64(step)
		}
		s.Actors = append(s.Actors, top[i].Actor)
		s.Points = append(s.Points, pts)
	}
	for j := range s.Raid {
		s.Raid[j] /= float64(step)
	}
	return s
}
