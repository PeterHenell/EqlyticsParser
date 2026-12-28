package parquet

import (
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// Row types. Character, server and date are not columns: they are Hive
// partition directories (character=X/server=Y/date=Z) and DuckDB adds them
// back as columns when reading with hive_partitioning. Timestamps are
// written as local (not UTC-adjusted) TIMESTAMP, matching the log.

// EventRow is one row of the events dataset (every parsed line except
// unknown ones).
type EventRow struct {
	LogID          string    `parquet:"log_id,dict"`
	LineNo         int64     `parquet:"line_no"`
	TS             time.Time `parquet:"ts,timestamp(millisecond:local)"`
	EventType      string    `parquet:"event_type,dict"`
	Source         string    `parquet:"source,optional,dict"`
	SourceOwner    string    `parquet:"source_owner,optional,dict"`
	Target         string    `parquet:"target,optional,dict"`
	SourceIsPlayer bool      `parquet:"source_is_player"`
	TargetIsPlayer bool      `parquet:"target_is_player"`
	SourceIsSelf   bool      `parquet:"source_is_self"`
	TargetIsSelf   bool      `parquet:"target_is_self"`
	Verb           string    `parquet:"verb,optional,dict"`
	Spell          string    `parquet:"spell,optional,dict"`
	DamageType     string    `parquet:"damage_type,optional,dict"`
	Amount         *int64    `parquet:"amount,optional"`
	Intended       *int64    `parquet:"intended_amount,optional"`
	Overheal       *int64    `parquet:"overheal,optional"`
	Outcome        string    `parquet:"outcome,optional,dict"`
	Modifiers      []string  `parquet:"modifiers,list"`
	Item           string    `parquet:"item,optional"`
	ItemQty        *int64    `parquet:"item_qty,optional"`
	CombatID       int64     `parquet:"combat_id"`
	EncounterID    int64     `parquet:"encounter_id"`
	Raw            string    `parquet:"raw"`
}

// UnparsedRow keeps lines no rule recognised, so coverage stays visible.
type UnparsedRow struct {
	LogID  string    `parquet:"log_id,dict"`
	LineNo int64     `parquet:"line_no"`
	TS     time.Time `parquet:"ts,timestamp(millisecond:local)"`
	Raw    string    `parquet:"raw"`
}

// CombatRow is one finished fight.
type CombatRow struct {
	LogID        string    `parquet:"log_id,dict"`
	CombatID     int64     `parquet:"combat_id"`
	EncounterID  int64     `parquet:"encounter_id"`
	Enemy        string    `parquet:"enemy,dict"`
	StartTS      time.Time `parquet:"start_ts,timestamp(millisecond:local)"`
	EndTS        time.Time `parquet:"end_ts,timestamp(millisecond:local)"`
	DurationS    int64     `parquet:"duration_s"`
	DamageDealt  int64     `parquet:"damage_dealt"`
	DamageTaken  int64     `parquet:"damage_taken"`
	Killed       bool      `parquet:"killed"`
	Participants []string  `parquet:"participants,list"`
	EndReason    string    `parquet:"end_reason,dict"`
}

// EncounterRow is one finished encounter (overlapping fights).
type EncounterRow struct {
	LogID        string    `parquet:"log_id,dict"`
	EncounterID  int64     `parquet:"encounter_id"`
	StartTS      time.Time `parquet:"start_ts,timestamp(millisecond:local)"`
	EndTS        time.Time `parquet:"end_ts,timestamp(millisecond:local)"`
	DurationS    int64     `parquet:"duration_s"`
	PrimaryEnemy string    `parquet:"primary_enemy,dict"`
	Enemies      []string  `parquet:"enemies,list"`
	DamageDealt  int64     `parquet:"damage_dealt"`
	DamageTaken  int64     `parquet:"damage_taken"`
	Healing      int64     `parquet:"healing"`
	Overheal     int64     `parquet:"overheal"`
	Kills        int64     `parquet:"kills"`
	CombatIDs    []int64   `parquet:"combat_ids,list"`
	// Set on copies only (see CopyEncounters and TrimEncounter): the name the user gave it,
	// and the "log_id:encounter_id" of the encounters it was copied from.
	Name    string   `parquet:"name,optional"`
	Sources []string `parquet:"sources,list"`
}

// PlayerRow is one known player on a server.
type PlayerRow struct {
	Name   string `parquet:"name"`
	Class  string `parquet:"class,optional,dict"`
	Level  int64  `parquet:"level,optional"`
	Source string `parquet:"source,dict"`
}

func ptr(v int64) *int64 { return &v }

func eventRow(ev *model.Event) EventRow {
	r := EventRow{
		LogID: ev.LogID, LineNo: ev.LineNo, TS: ev.TS, EventType: string(ev.Type),
		Source: ev.Source, SourceOwner: ev.SourceOwner, Target: ev.Target,
		SourceIsPlayer: ev.SourceIsPlayer, TargetIsPlayer: ev.TargetIsPlayer,
		SourceIsSelf: ev.SourceIsSelf, TargetIsSelf: ev.TargetIsSelf,
		Verb: ev.Verb, Spell: ev.Spell, DamageType: ev.DamageType, Outcome: ev.Outcome,
		Modifiers: ev.Modifiers, Item: ev.Item,
		CombatID: ev.CombatID, EncounterID: ev.EncounterID, Raw: ev.Raw,
	}
	if ev.HasAmount {
		r.Amount = ptr(ev.Amount)
	}
	if ev.IsHeal() {
		r.Intended, r.Overheal = ptr(ev.Intended), ptr(ev.Overheal)
	}
	if ev.ItemQty != 0 {
		r.ItemQty = ptr(ev.ItemQty)
	}
	if r.Modifiers == nil {
		r.Modifiers = []string{}
	}
	return r
}

func combatRow(c *enrich.Combat) CombatRow {
	return CombatRow{LogID: c.LogID, CombatID: c.CombatID, EncounterID: c.EncounterID, Enemy: c.Enemy,
		StartTS: c.Start, EndTS: c.End, DurationS: c.DurationS, DamageDealt: c.DamageDealt,
		DamageTaken: c.DamageTaken, Killed: c.Killed, Participants: append([]string{}, c.Participants...),
		EndReason: c.EndReason}
}

func encounterRow(e *enrich.Encounter) EncounterRow {
	return EncounterRow{LogID: e.LogID, EncounterID: e.EncounterID, StartTS: e.Start, EndTS: e.End,
		DurationS: e.DurationS, PrimaryEnemy: e.PrimaryEnemy, Enemies: append([]string{}, e.Enemies...),
		DamageDealt: e.DamageDealt, DamageTaken: e.DamageTaken, Healing: e.Healing, Overheal: e.Overheal,
		Kills: int64(e.Kills), CombatIDs: append([]int64{}, e.CombatIDs...), Sources: []string{}}
}
