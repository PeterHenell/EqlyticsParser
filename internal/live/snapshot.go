package live

import "time"

// Snapshot is what browsers receive, once on connect and then every second.
type Snapshot struct {
	LogTime   time.Time          `json:"log_time"` // log clock "now"
	Status    any                `json:"status,omitempty"`
	Lines     int64              `json:"lines"`
	Unknown   int64              `json:"unknown"`
	Encounter *Current           `json:"encounter"` // current, or the last one when idle
	Session   *SessionTotals     `json:"session"`
	Recent    []EncounterSummary `json:"recent"` // newest first, without per-actor rows
	Feed      []FeedItem         `json:"feed"`
}

// Current is the encounter in progress (Active) or the last one.
type Current struct {
	ID            int64        `json:"id"`
	Active        bool         `json:"active"`
	Start         time.Time    `json:"start"`
	DurationS     int64        `json:"duration_s"`
	PrimaryEnemy  string       `json:"primary_enemy"`
	Enemies       []EnemyState `json:"enemies"`
	Kills         int          `json:"kills"`
	TotalDamage   int64        `json:"total_damage"`
	TotalHealing  int64        `json:"total_healing"`
	TotalOverheal int64        `json:"total_overheal"`
	Damage        []Row        `json:"damage"`  // Rate = DPS, Rolling = last 10 s
	Taken         []Row        `json:"taken"`   // damage taken from enemies
	Healing       []Row        `json:"healing"` // Total = effective, Rate = HPS
	Spells        []SpellRow   `json:"spells"`  // healing by healer and spell
	Series        *Series      `json:"series"`  // DPS over time
}

// Series is damage per second over the encounter, in buckets of Step
// seconds starting at Start: the raid total and the top actors.
type Series struct {
	Start  time.Time   `json:"start"`
	Step   int64       `json:"step_s"`
	Raid   []float64   `json:"raid"`
	Actors []string    `json:"actors"`
	Points [][]float64 `json:"points"` // Points[i] belongs to Actors[i]
}

// EnemyState is one fight of the encounter.
type EnemyState struct {
	Name   string `json:"name"`
	Damage int64  `json:"damage"`
	Killed bool   `json:"killed"`
	Active bool   `json:"active"`
}

// Row is one actor in a ranked list.
type Row struct {
	Actor    string  `json:"actor"`
	Total    int64   `json:"total"`
	Overheal int64   `json:"overheal,omitempty"`
	Rate     float64 `json:"rate"`
	Rolling  float64 `json:"rolling,omitempty"`
	IsPlayer bool    `json:"is_player"`
}

// SpellRow is healing by one healer with one spell.
type SpellRow struct {
	Actor    string `json:"actor"`
	Spell    string `json:"spell"`
	Total    int64  `json:"total"`
	Overheal int64  `json:"overheal"`
}

// SessionTotals cover everything since the tail started.
type SessionTotals struct {
	Damage  []Row `json:"damage"`
	Healing []Row `json:"healing"`
	Taken   []Row `json:"taken"`
}

// EncounterSummary is a finished encounter.
type EncounterSummary struct {
	ID             int64     `json:"id"`
	LogID          string    `json:"log_id"`
	Start          time.Time `json:"start"`
	DurationS      int64     `json:"duration_s"`
	PrimaryEnemy   string    `json:"primary_enemy"`
	DamageDealt    int64     `json:"damage_dealt"`
	Healing        int64     `json:"healing"`
	Overheal       int64     `json:"overheal"`
	Kills          int       `json:"kills"`
	Damage         []Row     `json:"damage,omitempty"`
	HealingByActor []Row     `json:"healing_by_actor,omitempty"`
	Taken          []Row     `json:"taken,omitempty"`
}

// FeedItem is a kill or death (a player, or a pet of anyone).
type FeedItem struct {
	TS    time.Time `json:"ts"`
	Kind  string    `json:"kind"` // kill, death, pet_death
	Actor string    `json:"actor"`
	Text  string    `json:"text"`
}
