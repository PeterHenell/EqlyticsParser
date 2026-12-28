package parquet

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	pq "github.com/parquet-go/parquet-go"
)

// Copies: renaming, merging or trimming encounters never rewrites the parsed data.
// Instead the rows of the source encounters (events, fights, encounter) are
// copied into new part files under a log id of their own ("copy" + hex),
// with the new name, and the copy lists its sources. The sources stay as
// they are and are still listed. A reparse purges only the parsed log's own parts, so copies survive
// Reparsing a log (purge) deletes the copies made from it too, so the user
// renames, merges and trims again on the fresh data (Peter's call, 2026-12-17).

// CopyPrefix starts the log id of every copy.
const CopyPrefix = "copy"

// IsCopy reports whether a log id belongs to a copy.
func IsCopy(logID string) bool { return strings.HasPrefix(logID, CopyPrefix) }

// EncounterRef names one stored encounter.
type EncounterRef struct {
	LogID string `json:"log_id"`
	ID    int64  `json:"id"`
}

func (r EncounterRef) String() string { return fmt.Sprintf("%s:%d", r.LogID, r.ID) }

// ErrNoEncounter is returned when a source encounter is not stored.
var ErrNoEncounter = errors.New("encounter not found")

// stored is one source encounter as found on disk.
type stored struct {
	ref               EncounterRef
	row               EncounterRow
	character, server string // partition values
}

// CopyEncounters writes one new encounter made of the rows of srcs, named
// name, and returns it. With one source it is a renamed copy; with more, a
// merge (durations, totals and kills are summed). The sources must belong
// to one character on one server.
func CopyEncounters(data string, srcs []EncounterRef, name string) (*EncounterRow, error) {
	if len(srcs) == 0 {
		return nil, errors.New("no encounters to copy")
	}
	seen := map[EncounterRef]bool{}
	var found []stored
	for _, ref := range srcs {
		if seen[ref] {
			continue
		}
		seen[ref] = true
		s, err := findEncounter(data, ref)
		if err != nil {
			return nil, err
		}
		if len(found) > 0 && (s.character != found[0].character || s.server != found[0].server) {
			return nil, errors.New("only encounters of the same character and server can be merged")
		}
		found = append(found, s)
	}
	sort.Slice(found, func(i, j int) bool { return found[i].row.StartTS.Before(found[j].row.StartTS) })
	character, server := found[0].character, found[0].server
	id := newCopyID()

	// Fight ids are first line numbers, unique within a log; sources from
	// different logs may clash, so those get an offset.
	enc := EncounterRow{LogID: id, EncounterID: found[0].row.EncounterID, StartTS: found[0].row.StartTS,
		Name: name, Enemies: []string{}, CombatIDs: []int64{}, Sources: []string{}}
	var combats []CombatRow
	events := map[string][]EventRow{} // by date
	usedCombat := map[int64]bool{}
	enemyDamage := map[string]int64{}
	for i, s := range found {
		offset := int64(0)
		for _, c := range s.row.CombatIDs {
			if usedCombat[c] {
				offset = int64(i) << 40
				break
			}
		}
		cs, err := readWhere(data, Combats, s.ref.LogID, nil, func(r CombatRow) bool { return r.EncounterID == s.ref.ID })
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			c.LogID, c.EncounterID, c.CombatID = id, enc.EncounterID, c.CombatID+offset
			usedCombat[c.CombatID] = true
			enemyDamage[c.Enemy] += c.DamageDealt
			combats = append(combats, c)
		}
		dates := datesBetween(s.row.StartTS, s.row.EndTS)
		evs, err := readWhere(data, Events, s.ref.LogID, dates, func(r EventRow) bool { return r.EncounterID == s.ref.ID })
		if err != nil {
			return nil, err
		}
		for _, e := range evs {
			e.LogID, e.EncounterID = id, enc.EncounterID
			if e.CombatID != 0 {
				e.CombatID += offset
			}
			d := e.TS.Format("2006-01-02")
			events[d] = append(events[d], e)
		}
		r := s.row
		if r.EndTS.After(enc.EndTS) {
			enc.EndTS = r.EndTS
		}
		enc.DurationS += r.DurationS
		enc.DamageDealt += r.DamageDealt
		enc.DamageTaken += r.DamageTaken
		enc.Healing += r.Healing
		enc.Overheal += r.Overheal
		enc.Kills += r.Kills
		for _, e := range r.Enemies {
			if !slices.Contains(enc.Enemies, e) {
				enc.Enemies = append(enc.Enemies, e)
			}
		}
		for _, c := range r.CombatIDs {
			enc.CombatIDs = append(enc.CombatIDs, c+offset)
		}
		enc.Sources = append(enc.Sources, s.ref.String())
		if len(found) == 1 {
			enc.PrimaryEnemy = r.PrimaryEnemy
		}
	}
	if enc.PrimaryEnemy == "" { // merge: the enemy that took the most damage
		var best int64 = -1
		for _, s := range found {
			for _, e := range s.row.Enemies {
				if enemyDamage[e] > best {
					enc.PrimaryEnemy, best = e, enemyDamage[e]
				}
			}
		}
	}

	if err := writeCopy(data, character, server, &enc, combats, events); err != nil {
		return nil, err
	}
	return &enc, nil
}

// writeCopy stores a copy: its events (by date), fights and encounter row.
func writeCopy(data, character, server string, enc *EncounterRow, combats []CombatRow, events map[string][]EventRow) error {
	id := enc.LogID
	// Events and fights first, the encounter last: queries start from the
	// encounter, so it appears only once its rows are all there.
	var written []string
	fail := func(err error) error {
		for _, p := range written {
			os.Remove(p)
		}
		return err
	}
	dates := make([]string, 0, len(events))
	for d := range events {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	for _, d := range dates {
		rows := events[d]
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].LineNo < rows[j].LineNo })
		p, err := writeFile(partitionDir(data, Events, character, server, d), partName(id, rows[0].LineNo, rows[len(rows)-1].LineNo), rows)
		if err != nil {
			return fail(err)
		}
		written = append(written, p)
	}
	byDate := map[string][]CombatRow{}
	for _, c := range combats {
		d := c.StartTS.Format("2006-01-02")
		byDate[d] = append(byDate[d], c)
	}
	for d, rows := range byDate {
		sort.Slice(rows, func(i, j int) bool { return rows[i].CombatID < rows[j].CombatID })
		p, err := writeFile(partitionDir(data, Combats, character, server, d), partName(id, rows[0].CombatID, rows[len(rows)-1].CombatID), rows)
		if err != nil {
			return fail(err)
		}
		written = append(written, p)
	}
	d := enc.StartTS.Format("2006-01-02")
	if _, err := writeFile(partitionDir(data, Encounters, character, server, d), partName(id, enc.EncounterID, enc.EncounterID), []EncounterRow{*enc}); err != nil {
		return fail(err)
	}
	return nil
}

// RenameCopy changes the name of a copy, rewriting only the copy's own
// encounter file (the parsed data is never rewritten).
func RenameCopy(data string, ref EncounterRef, name string) (*EncounterRow, error) {
	if !IsCopy(ref.LogID) {
		return nil, errors.New("only copies can be renamed in place")
	}
	parts, err := logParts(data, Encounters, ref.LogID)
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		rows, err := pq.ReadFile[EncounterRow](p)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			if rows[i].EncounterID != ref.ID {
				continue
			}
			rows[i].Name = name
			tmp, err := writeFile(filepath.Dir(p), filepath.Base(p)+".new", rows)
			if err != nil {
				return nil, err
			}
			if err := os.Rename(tmp, p); err != nil {
				os.Remove(tmp)
				return nil, err
			}
			return &rows[i], nil
		}
	}
	return nil, ErrNoEncounter
}

// DeleteCopy removes a copy's files.
func DeleteCopy(data, logID string) error {
	if !IsCopy(logID) {
		return errors.New("only copies can be deleted")
	}
	// The encounter first, so a half-deleted copy is not listed.
	for _, ds := range []string{Encounters, Combats, Events} {
		parts, err := logParts(data, ds, logID)
		if err != nil {
			return err
		}
		for _, p := range parts {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	return nil
}

// purgeCopiesOf deletes every copy made from logID's encounters, and
// copies made from those copies.
func purgeCopiesOf(data, logID string) error {
	gone := map[string]bool{logID: true}
	for {
		parts, err := filepath.Glob(filepath.Join(data, Encounters, "*", "*", "*", "part-"+CopyPrefix+"*.parquet"))
		if err != nil {
			return err
		}
		removed := false
		for _, p := range parts {
			rows, err := pq.ReadFile[EncounterRow](p)
			if err != nil {
				return err
			}
			for _, r := range rows {
				if gone[r.LogID] || !madeFrom(r, gone) {
					continue
				}
				if err := DeleteCopy(data, r.LogID); err != nil {
					return err
				}
				gone[r.LogID], removed = true, true
			}
		}
		if !removed {
			return nil
		}
	}
}

func madeFrom(r EncounterRow, logs map[string]bool) bool {
	for _, s := range r.Sources {
		if i := strings.LastIndexByte(s, ':'); i > 0 && logs[s[:i]] {
			return true
		}
	}
	return false
}

func newCopyID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return CopyPrefix + hex.EncodeToString(b)
}

// findEncounter reads one encounter row and its partition.
func findEncounter(data string, ref EncounterRef) (stored, error) {
	parts, err := logParts(data, Encounters, ref.LogID)
	if err != nil {
		return stored{}, err
	}
	for _, p := range parts {
		rows, err := pq.ReadFile[EncounterRow](p)
		if err != nil {
			return stored{}, err
		}
		for _, r := range rows {
			if r.EncounterID == ref.ID {
				return stored{ref: ref, row: r, character: partValue(p, "character"), server: partValue(p, "server")}, nil
			}
		}
	}
	return stored{}, fmt.Errorf("%w: %s", ErrNoEncounter, ref)
}

// partValue reads key=value from a Hive partition path.
func partValue(path, key string) string {
	for _, seg := range strings.Split(filepath.ToSlash(path), "/") {
		if v, ok := strings.CutPrefix(seg, key+"="); ok {
			return v
		}
	}
	return ""
}

// readWhere reads a log's rows of a dataset that keep returns true for,
// only from the given date partitions when dates is non-nil.
func readWhere[T any](data, dataset, logID string, dates []string, keep func(T) bool) ([]T, error) {
	parts, err := logParts(data, dataset, logID)
	if err != nil {
		return nil, err
	}
	var out []T
	for _, p := range parts {
		if dates != nil && !slices.Contains(dates, partValue(p, "date")) {
			continue
		}
		rows, err := pq.ReadFile[T](p)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if keep(r) {
				out = append(out, r)
			}
		}
	}
	return out, nil
}

// datesBetween lists the YYYY-MM-DD days from a to b (b may be zero).
func datesBetween(a, b time.Time) []string {
	if b.Before(a) {
		b = a
	}
	var out []string
	for d := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, a.Location()); !d.After(b); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}
