package analytics

import (
	"context"
	"strings"

	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// TrimmedPrefix starts the default name of a trimmed encounter.
const TrimmedPrefix = "Trimmed "

// ActivitySecond is the damage done to the enemies in one second.
type ActivitySecond struct {
	Second int64 `json:"s"`      // from the encounter's start
	Direct int64 `json:"direct"` // hits
	DoT    int64 `json:"dot"`    // damage over time
}

// Activity is an encounter second by second, to pick the part to keep when
// trimming it.
type Activity struct {
	// Span is the encounter's length on the clock; Segments are the
	// stretches its duration counts (more than one for a merge).
	Span     int64             `json:"span_s"`
	Segments []parquet.Segment `json:"segments"`
	Seconds  []ActivitySecond  `json:"seconds"` // only seconds with damage
	// LastAttack is the second of the last attack on an enemy, hit or
	// miss; after it only damage over time and damage shields are left.
	// -1 when there was none.
	LastAttack int64 `json:"last_attack_s"`
}

// Activity returns an encounter's damage per second and its last attack.
func (s *Service) Activity(ctx context.Context, logID string, id int64) (*Activity, error) {
	data, err := s.data()
	if err != nil {
		return nil, err
	}
	enc, err := s.row(ctx, logID, id)
	if err != nil {
		return nil, err
	}
	a := &Activity{Seconds: []ActivitySecond{}, LastAttack: -1}
	if a.Span, a.Segments, err = parquet.Segments(data, parquet.EncounterRef{LogID: logID, ID: id}); err != nil {
		return nil, notFound(err)
	}
	r, err := s.query(ctx, `SELECT (epoch(e.ts) - epoch($3::TIMESTAMP))::BIGINT AS s,
  coalesce(sum(e.amount) FILTER (e.event_type NOT IN ('dot', 'miss')), 0)::BIGINT AS direct,
  coalesce(sum(e.amount) FILTER (e.event_type = 'dot'), 0)::BIGINT AS dot,
  bool_or(e.event_type NOT IN ('dot', 'damage_shield')) AS attack
`+fightJoin+` AND ((`+isDamageDone+`) OR (e.event_type = 'miss' AND e.target = c.enemy))
GROUP BY 1 ORDER BY 1`, logID, id, enc.Start)
	if err != nil {
		return nil, err
	}
	for i := range r.Rows {
		x := ActivitySecond{Second: r.i64(i, "s"), Direct: r.i64(i, "direct"), DoT: r.i64(i, "dot")}
		if r.boolean(i, "attack") {
			a.LastAttack = x.Second
		}
		if x.Direct+x.DoT > 0 {
			a.Seconds = append(a.Seconds, x)
		}
	}
	return a, nil
}

// TrimmedName is the default name for a trimmed copy of e.
func TrimmedName(e *EncounterRow) string {
	name := e.Name
	if name == "" {
		name = e.PrimaryEnemy
	}
	if !strings.HasPrefix(name, TrimmedPrefix) {
		name = TrimmedPrefix + name
	}
	if r := []rune(name); len(r) > MaxNameLen {
		name = string(r[:MaxNameLen])
	}
	return strings.TrimSpace(name)
}

// Trim copies the seconds from (included) to to (not included) of an
// encounter into a new encounter named name (TrimmedName when empty), and
// returns it. The trimmed encounter stays as it is.
func (s *Service) Trim(ctx context.Context, logID string, id, from, to int64, name string) (*EncounterRow, error) {
	name, err := CleanName(name)
	if err != nil {
		return nil, err
	}
	data, err := s.data()
	if err != nil {
		return nil, err
	}
	if name == "" {
		cur, err := s.row(ctx, logID, id)
		if err != nil {
			return nil, err
		}
		name = TrimmedName(cur)
	}
	c, err := parquet.TrimEncounter(data, parquet.EncounterRef{LogID: logID, ID: id}, from, to, name)
	if err != nil {
		return nil, notFound(err)
	}
	return s.row(ctx, c.LogID, c.EncounterID)
}
