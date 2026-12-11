package parquet

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	pq "github.com/parquet-go/parquet-go"
)

// Dataset directory names under the data folder.
const (
	Events     = "events"
	Unparsed   = "unparsed"
	Combats    = "combats"
	Encounters = "encounters"
	Players    = "players"
)

// Datasets lists the datasets DuckDB exposes as views.
var Datasets = []string{Events, Unparsed, Combats, Encounters, Players}

const rowGroupRows = 128 * 1024

// writeFile writes rows to dir/name atomically: write a temp file, fsync,
// then rename. Readers globbing *.parquet never see a partial file.
func writeFile[T any](dir, name string, rows []T) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	final := uniquePath(dir, name)
	tmp := final + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	w := pq.NewGenericWriter[T](f, pq.Compression(&pq.Zstd), pq.MaxRowsPerRowGroup(rowGroupRows))
	if _, err = w.Write(rows); err == nil {
		err = w.Close()
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, final)
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return final, nil
}

// uniquePath returns dir/name, or dir/name-2.parquet etc. if taken.
func uniquePath(dir, name string) string {
	p := filepath.Join(dir, name)
	base := strings.TrimSuffix(name, ".parquet")
	for i := 2; fileExists(p) || fileExists(p+".tmp"); i++ {
		p = filepath.Join(dir, base+"-"+strconv.Itoa(i)+".parquet")
	}
	return p
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// partName is part-<log_id>-<first>-<last>.parquet; first/last are line
// numbers (events) or ids (combats, encounters), which are line numbers too.
func partName(logID string, first, last int64) string {
	return fmt.Sprintf("part-%s-%d-%d.parquet", logID, first, last)
}

// partitionDir is <data>/<dataset>/character=X/server=Y[/date=Z].
func partitionDir(data, dataset, character, server, date string) string {
	d := filepath.Join(data, dataset, "character="+pathSafe(character), "server="+pathSafe(server))
	if date != "" {
		d = filepath.Join(d, "date="+date)
	}
	return d
}

func pathSafe(s string) string {
	if s == "" {
		return "unknown"
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|=`, r) {
			return '_'
		}
		return r
	}, s)
}

// logParts finds the part files of one log in a dataset.
func logParts(data, dataset, logID string) ([]string, error) {
	var out []string
	prefix := "part-" + logID + "-"
	err := filepath.WalkDir(filepath.Join(data, dataset), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return filepath.SkipDir
			}
			return err
		}
		if !d.IsDir() && strings.HasPrefix(d.Name(), prefix) && strings.HasSuffix(d.Name(), ".parquet") {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}
