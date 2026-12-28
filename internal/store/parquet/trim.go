package parquet

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/metrics"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// EndTrimmed is the end_reason of a fight whose end was trimmed off.
const EndTrimmed = "trimmed"

// ErrEmptyTrim is returned when no fight has anything in the kept part.
var ErrEmptyTrim = errors.New("there is no fighting in the part to keep")

// Segment is a stretch of combat time in seconds from the start of an
// encounter: From is included, To is not.
type Segment struct {
	From int64 `json:"from_s"`
	To   int64 `json:"to_s"`
}

// span is the encounter's length on the clock in inclusive seconds. For a
// merge it includes the time between the merged encounters.
func (r EncounterRow) span() int64 {
	return max(int64(r.EndTS.Sub(r.StartTS)/time.Second)+1, 1)
}

// Segments returns an encounter's span in seconds and the stretches its
// duration counts: one, or for a merge one per merged encounter (they can
// lie far apart, or overlap).
func Segments(data string, ref EncounterRef) (span int64, segs []Segment, err error) {
	s, err := findEncounter(data, ref)
	if err != nil {
		return 0, nil, err
	}
	segs, err = segments(data, s.row)
	return s.row.span(), segs, err
}

func segments(data string, r EncounterRow) ([]Segment, error) {
	whole := []Segment{{0, r.span()}}
	if r.DurationS == r.span() && len(r.Sources) < 2 {
		return whole, nil
	}
	var out []Segment
	for _, src := range r.Sources {
		ref, ok := parseRef(src)
		if !ok {
			return whole, nil
		}
		s, err := findEncounter(data, ref)
		if errors.Is(err, ErrNoEncounter) {
			return whole, nil
		} else if err != nil {
			return nil, err
		}
		sub, err := segments(data, s.row)
		if err != nil {
			return nil, err
		}
		// The source may start earlier and end later (r is trimmed).
		offset := int64(s.row.StartTS.Sub(r.StartTS) / time.Second)
		for _, g := range sub {
			if g = (Segment{max(g.From+offset, 0), min(g.To+offset, r.span())}); g.From < g.To {
				out = append(out, g)
			}
		}
	}
	if len(out) == 0 {
		return whole, nil
	}
	return out, nil
}

// parseRef reads the "log_id:encounter_id" of EncounterRow.Sources.
func parseRef(s string) (EncounterRef, bool) {
	i := strings.LastIndexByte(s, ':')
	if i < 0 {
		return EncounterRef{}, false
	}
	id, err := strconv.ParseInt(s[i+1:], 10, 64)
	return EncounterRef{LogID: s[:i], ID: id}, err == nil
}

// TrimEncounter writes a copy of an encounter, named name, that keeps only
// the seconds from (included) to to (not included), counted from its start,
// and returns it. Fights, totals and kills are counted again from the kept
// events. The source stays as it is.
func TrimEncounter(data string, ref EncounterRef, from, to int64, name string) (*EncounterRow, error) {
	src, err := findEncounter(data, ref)
	if err != nil {
		return nil, err
	}
	span := src.row.span()
	if from < 0 || to > span || from >= to {
		return nil, fmt.Errorf("the part to keep must lie within the encounter's %d seconds", span)
	}
	if from == 0 && to == span {
		return nil, errors.New("nothing to trim: the whole encounter is selected")
	}
	segs, err := segments(data, src.row)
	if err != nil {
		return nil, err
	}

	id := newCopyID()
	enc := EncounterRow{LogID: id, EncounterID: src.row.EncounterID, Name: name,
		StartTS: src.row.StartTS.Add(time.Duration(from) * time.Second),
		EndTS:   src.row.StartTS.Add(time.Duration(to-1) * time.Second),
		Enemies: []string{}, CombatIDs: []int64{}, Sources: []string{ref.String()}}
	for _, g := range segs {
		enc.DurationS += max(min(g.To, to)-max(g.From, from), 0)
	}
	enc.DurationS = max(enc.DurationS, 1)

	all, err := readWhere(data, Combats, ref.LogID, nil, func(r CombatRow) bool { return r.EncounterID == ref.ID })
	if err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool { return all[i].CombatID < all[j].CombatID })
	fights := map[int64]*CombatRow{}
	for i := range all {
		c := &all[i]
		c.DamageDealt, c.DamageTaken, c.Killed, c.Participants = 0, 0, false, []string{}
		fights[c.CombatID] = c
	}

	evs, err := readWhere(data, Events, ref.LogID, datesBetween(src.row.StartTS, src.row.EndTS), func(r EventRow) bool {
		if r.EncounterID != ref.ID {
			return false
		}
		s := int64(r.TS.Sub(src.row.StartTS) / time.Second)
		// An encounter also holds what the log says between its last hit
		// and the end of the fight gap (heals, the kill): keep that when
		// the end is not trimmed.
		return s >= from && (s < to || to == span)
	})
	if err != nil {
		return nil, err
	}
	events := map[string][]EventRow{} // by date
	active := map[int64]bool{}
	for _, e := range evs {
		e.LogID = id
		d := e.TS.Format("2006-01-02")
		events[d] = append(events[d], e)
		var amount int64
		if e.Amount != nil {
			amount = *e.Amount
		}
		ev := model.Event{Type: model.EventType(e.EventType), Source: e.Source, Target: e.Target,
			CombatID: e.CombatID, EncounterID: e.EncounterID}
		if metrics.IsHealing(&ev) {
			enc.Healing += amount
			if e.Overheal != nil {
				enc.Overheal += *e.Overheal
			}
		}
		c := fights[e.CombatID]
		if c == nil {
			continue
		}
		active[c.CombatID] = true
		switch {
		case metrics.IsDamageDone(&ev, c.Enemy):
			c.DamageDealt += amount
			if e.SourceOwner != "" && !slices.Contains(c.Participants, e.SourceOwner) {
				c.Participants = append(c.Participants, e.SourceOwner)
			}
		case metrics.IsDamageTaken(&ev, c.Enemy):
			c.DamageTaken += amount
		case ev.Type == model.Slain && e.Target == c.Enemy:
			c.Killed = true
		}
	}

	var combats []CombatRow
	enemyDamage := map[string]int64{}
	for _, c := range all {
		if !active[c.CombatID] {
			continue
		}
		if c.StartTS.Before(enc.StartTS) {
			c.StartTS = enc.StartTS
		}
		if c.EndTS.After(enc.EndTS) {
			c.EndTS, c.EndReason = enc.EndTS, EndTrimmed
		}
		// Only its kill can be left, just after its last hit.
		if c.EndTS.Before(c.StartTS) {
			c.EndTS = c.StartTS
		}
		c.LogID, c.DurationS = id, int64(c.EndTS.Sub(c.StartTS)/time.Second)+1
		sort.Strings(c.Participants)
		combats = append(combats, c)
		enc.CombatIDs = append(enc.CombatIDs, c.CombatID)
		enc.DamageDealt += c.DamageDealt
		enc.DamageTaken += c.DamageTaken
		if c.Killed {
			enc.Kills++
		}
		if !slices.Contains(enc.Enemies, c.Enemy) {
			enc.Enemies = append(enc.Enemies, c.Enemy)
		}
		enemyDamage[c.Enemy] += c.DamageDealt
	}
	if len(combats) == 0 {
		return nil, ErrEmptyTrim
	}
	enc.PrimaryEnemy = enc.Enemies[0]
	for _, e := range enc.Enemies {
		if enemyDamage[e] > enemyDamage[enc.PrimaryEnemy] {
			enc.PrimaryEnemy = e
		}
	}
	if err := writeCopy(data, src.character, src.server, &enc, combats, events); err != nil {
		return nil, err
	}
	return &enc, nil
}
