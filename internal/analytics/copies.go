package analytics

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/PeterHenell/EqlyticsParser/internal/metrics"
	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// Renaming and merging write copies of the encounters' rows (see
// parquet.CopyEncounters); the parsed data is never rewritten.

// MaxNameLen caps an encounter name, in characters.
const MaxNameLen = 120

// setCopy fills the copy fields from row i (columns name, sources, log_id
// or the row's LogID).
func (e *EncounterRow) setCopy(r rows, i int) {
	e.Name = r.str(i, "name")
	e.Sources = r.strs(i, "sources")
	e.IsCopy = parquet.IsCopy(e.LogID)
}

// CleanName collapses spaces and checks the length.
func CleanName(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > MaxNameLen {
		return "", fmt.Errorf("the name is too long (at most %d characters)", MaxNameLen)
	}
	return s, nil
}

// row returns one encounter's list row.
func (s *Service) row(ctx context.Context, logID string, id int64) (*EncounterRow, error) {
	r, err := s.query(ctx, `SELECT log_id, encounter_id, character, server, start_ts, duration_s, primary_enemy,
  name, sources, len(enemies) AS n_enemies, damage_dealt, damage_taken, healing, overheal, kills
FROM encounters WHERE log_id = $1 AND encounter_id = $2 LIMIT 1`, logID, id)
	if err != nil {
		return nil, err
	}
	if len(r.Rows) == 0 {
		return nil, ErrNotFound
	}
	e := &EncounterRow{LogID: logID, ID: id, Character: r.str(0, "character"), Server: r.str(0, "server"),
		Start: r.ts(0, "start_ts"), DurationS: r.i64(0, "duration_s"), PrimaryEnemy: r.str(0, "primary_enemy"),
		Enemies: r.i64(0, "n_enemies"), DamageDealt: r.i64(0, "damage_dealt"), DamageTaken: r.i64(0, "damage_taken"),
		Healing: r.i64(0, "healing"), Overheal: r.i64(0, "overheal"), Kills: r.i64(0, "kills")}
	e.DPS = metrics.Rate(e.DamageDealt, e.DurationS)
	e.setCopy(r, 0)
	return e, nil
}

func (s *Service) data() (string, error) {
	if s.DB == nil || s.DB.Dir() == "" {
		return "", errors.New("no data folder")
	}
	return s.DB.Dir(), nil
}

func notFound(err error) error {
	if errors.Is(err, parquet.ErrNoEncounter) {
		return ErrNotFound
	}
	return err
}

// Rename names an encounter and returns it; its log id and id change when
// a copy is made, so callers should follow the returned row.
//
//   - A parsed encounter is copied under the new name (its copy replaces it
//     in lists).
//   - A copy keeps its rows and gets the new name.
//   - An empty name on a renamed (one-source) copy deletes the copy, so the
//     original shows again; on a merge it clears the name.
func (s *Service) Rename(ctx context.Context, logID string, id int64, name string) (*EncounterRow, error) {
	name, err := CleanName(name)
	if err != nil {
		return nil, err
	}
	data, err := s.data()
	if err != nil {
		return nil, err
	}
	cur, err := s.row(ctx, logID, id)
	if err != nil {
		return nil, err
	}
	ref := parquet.EncounterRef{LogID: logID, ID: id}
	switch {
	case !cur.IsCopy && name == "":
		return cur, nil
	case !cur.IsCopy:
		c, err := parquet.CopyEncounters(data, []parquet.EncounterRef{ref}, name)
		if err != nil {
			return nil, notFound(err)
		}
		return s.row(ctx, c.LogID, c.EncounterID)
	case name == "" && len(cur.Sources) == 1:
		return s.DeleteCopy(ctx, logID, id)
	default:
		if _, err := parquet.RenameCopy(data, ref, name); err != nil {
			return nil, notFound(err)
		}
		return s.row(ctx, logID, id)
	}
}

// Merge copies the rows of several encounters into one new encounter named
// name, and returns it. The merged encounters are hidden from lists.
func (s *Service) Merge(ctx context.Context, refs []parquet.EncounterRef, name string) (*EncounterRow, error) {
	if len(refs) < 2 {
		return nil, errors.New("pick at least two encounters to merge")
	}
	name, err := CleanName(name)
	if err != nil {
		return nil, err
	}
	data, err := s.data()
	if err != nil {
		return nil, err
	}
	c, err := parquet.CopyEncounters(data, refs, name)
	if err != nil {
		return nil, notFound(err)
	}
	return s.row(ctx, c.LogID, c.EncounterID)
}

// DeleteCopy removes a renamed or merged copy, so the encounters it was
// made from show again, and returns the first of them.
func (s *Service) DeleteCopy(ctx context.Context, logID string, id int64) (*EncounterRow, error) {
	data, err := s.data()
	if err != nil {
		return nil, err
	}
	cur, err := s.row(ctx, logID, id)
	if err != nil {
		return nil, err
	}
	if !cur.IsCopy {
		return nil, errors.New("only a renamed or merged encounter can be undone")
	}
	if err := parquet.DeleteCopy(data, logID); err != nil {
		return nil, err
	}
	if len(cur.Sources) > 0 {
		var ref parquet.EncounterRef
		if i := strings.LastIndexByte(cur.Sources[0], ':'); i > 0 {
			fmt.Sscan(cur.Sources[0][i+1:], &ref.ID)
			ref.LogID = cur.Sources[0][:i]
			if e, err := s.row(ctx, ref.LogID, ref.ID); err == nil {
				return e, nil
			}
		}
	}
	return &EncounterRow{}, nil
}
