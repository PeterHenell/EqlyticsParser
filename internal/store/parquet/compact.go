package parquet

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	pq "github.com/parquet-go/parquet-go"
)

// CompactStats says what Compact did.
type CompactStats struct {
	Partitions int // partitions (per log) merged
	FilesIn    int
	FilesOut   int
}

// Compact merges, in every partition of every dataset, all part files of the
// same log into one file sorted by line (or fight) id. It is safe while
// readers glob *.parquet: inputs are first renamed to *.parquet.old (rolled
// back if any rename fails), then the merged file is renamed in, then the
// old files are deleted. Leftover *.old files are removed on the next run.
func Compact(data string) (CompactStats, error) {
	var st CompactStats
	steps := []struct {
		dataset string
		run     func(paths []string, dir, logID string) error
	}{
		{Events, func(p []string, d, id string) error {
			return merge(p, d, id, func(r EventRow) int64 { return r.LineNo })
		}},
		{Unparsed, func(p []string, d, id string) error {
			return merge(p, d, id, func(r UnparsedRow) int64 { return r.LineNo })
		}},
		{Combats, func(p []string, d, id string) error {
			return merge(p, d, id, func(r CombatRow) int64 { return r.CombatID })
		}},
		{Encounters, func(p []string, d, id string) error {
			return merge(p, d, id, func(r EncounterRow) int64 { return r.EncounterID })
		}},
	}
	for _, s := range steps {
		groups, err := groupParts(filepath.Join(data, s.dataset))
		if err != nil {
			return st, err
		}
		for k, paths := range groups {
			if len(paths) < 2 {
				continue
			}
			sort.Strings(paths)
			if err := s.run(paths, k.dir, k.logID); err != nil {
				return st, err
			}
			st.Partitions++
			st.FilesIn += len(paths)
			st.FilesOut++
		}
	}
	return st, nil
}

type groupKey struct{ dir, logID string }

// groupParts groups part files by (directory, log id) and removes leftovers
// of interrupted runs (*.tmp, *.old).
func groupParts(root string) (map[groupKey][]string, error) {
	out := map[groupKey][]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return filepath.SkipDir
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, ".parquet.old") || strings.HasSuffix(name, ".parquet.tmp") {
			os.Remove(p)
			return nil
		}
		if !strings.HasPrefix(name, "part-") || !strings.HasSuffix(name, ".parquet") {
			return nil
		}
		// part-<logid>-<first>-<last>[-n].parquet; log ids are hex, no dashes.
		rest := strings.TrimPrefix(name, "part-")
		logID, _, ok := strings.Cut(rest, "-")
		if !ok {
			return nil
		}
		k := groupKey{filepath.Dir(p), logID}
		out[k] = append(out[k], p)
		return nil
	})
	return out, err
}

func merge[T any](paths []string, dir, logID string, key func(T) int64) error {
	var rows []T
	for _, p := range paths {
		r, err := pq.ReadFile[T](p)
		if err != nil {
			return err
		}
		rows = append(rows, r...)
	}
	sort.SliceStable(rows, func(i, j int) bool { return key(rows[i]) < key(rows[j]) })
	// Write under a temporary name readers ignore, then swap.
	tmp, err := writeFile(dir, "merge-"+logID+".parquet.new", rows)
	if err != nil {
		return err
	}
	var moved []string
	for _, p := range paths {
		if err := os.Rename(p, p+".old"); err != nil {
			for _, m := range moved {
				os.Rename(m+".old", m)
			}
			os.Remove(tmp)
			return err
		}
		moved = append(moved, p)
	}
	final := uniquePath(dir, partName(logID, key(rows[0]), key(rows[len(rows)-1])))
	if err := os.Rename(tmp, final); err != nil {
		for _, m := range moved {
			os.Rename(m+".old", m)
		}
		os.Remove(tmp)
		return err
	}
	for _, m := range moved {
		os.Remove(m + ".old") // may fail on Windows while a reader has it open; cleaned up next run
	}
	return nil
}
