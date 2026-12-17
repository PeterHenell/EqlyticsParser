// Package duck queries the Parquet data folder with an in-process DuckDB.
//
// One in-memory database holds a view per dataset, and may read files in
// the data folder only (see sandbox):
//
//	CREATE VIEW events AS SELECT * FROM read_parquet('<data>/events/**/*.parquet',
//	    hive_partitioning = true, union_by_name = true);
//
// The glob is evaluated per query, so files written after Open are seen.
// A dataset without files yet has no view; views are refreshed before each
// query so it appears once its first file is written.
package duck

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	_ "github.com/duckdb/duckdb-go/v2" // registers the "duckdb" driver

	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// DB is a DuckDB connection with views over a data folder.
type DB struct {
	db    *sql.DB
	data  string
	views map[string]bool
}

// Open starts an in-memory DuckDB over the data folder.
func Open(data string) (*DB, error) {
	abs, err := filepath.Abs(data)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // views live in the connection's catalog
	d := &DB{db: db, data: abs, views: map[string]bool{}}
	if err := d.sandbox(); err != nil {
		db.Close()
		return nil, err
	}
	if err := d.refresh(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return d, nil
}

// sandbox limits file access to the data folder, so a query can read the
// stored Parquet files but nothing else on disk, and locks the settings so
// a query cannot lift the limit.
func (d *DB) sandbox() error {
	// Both spellings of the folder, since the view globs use forward
	// slashes and Windows paths use backslashes.
	var dirs []string
	for _, p := range []string{filepath.ToSlash(d.data) + "/", d.data + string(filepath.Separator)} {
		q := "'" + strings.ReplaceAll(p, "'", "''") + "'"
		if !slices.Contains(dirs, q) {
			dirs = append(dirs, q)
		}
	}
	for _, q := range []string{
		`SET allowed_directories = [` + strings.Join(dirs, ", ") + `]`,
		`SET enable_external_access = false`,
		`SET autoinstall_known_extensions = false`,
		`SET autoload_known_extensions = false`,
		`SET lock_configuration = true`,
	} {
		if _, err := d.db.Exec(q); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

// Dir is the data folder.
func (d *DB) Dir() string { return d.data }

// Close releases the database.
func (d *DB) Close() error { return d.db.Close() }

// Views lists the datasets that currently have a view.
func (d *DB) Views() []string {
	var out []string
	for _, ds := range parquet.Datasets {
		if d.views[ds] {
			out = append(out, ds)
		}
	}
	return out
}

func (d *DB) glob(dataset string) string {
	return filepath.ToSlash(filepath.Join(d.data, dataset)) + "/**/*.parquet"
}

func hasParquet(root string) bool {
	found := false
	filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		if err != nil || found {
			return filepath.SkipDir
		}
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".parquet") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func (d *DB) refresh(ctx context.Context) error {
	for _, ds := range parquet.Datasets {
		if d.views[ds] || !hasParquet(filepath.Join(d.data, ds)) {
			continue
		}
		q := fmt.Sprintf(`CREATE OR REPLACE VIEW %s AS SELECT * FROM read_parquet('%s', hive_partitioning = true, union_by_name = true)`,
			ds, strings.ReplaceAll(d.glob(ds), "'", "''"))
		if ds == parquet.Encounters {
			// Data written before copies existed has no name or sources
			// columns: add them, so the view always has them.
			q += ` UNION ALL BY NAME SELECT * FROM (SELECT NULL::VARCHAR AS name, []::VARCHAR[] AS sources) WHERE false`
		}
		if _, err := d.db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("view %s: %w", ds, err)
		}
		d.views[ds] = true
	}
	return nil
}

// Result is a query result with values as returned by the driver.
type Result struct {
	Columns []string
	Rows    [][]any
}

// Query runs one SQL statement and returns all rows.
func (d *DB) Query(ctx context.Context, query string, args ...any) (*Result, error) {
	if err := d.refresh(ctx); err != nil {
		return nil, err
	}
	rows, err := d.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	res := &Result{Columns: cols}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		res.Rows = append(res.Rows, vals)
	}
	return res, rows.Err()
}

// Has reports whether every dataset has data (and so a view) now.
func (d *DB) Has(ctx context.Context, datasets ...string) (bool, error) {
	if err := d.refresh(ctx); err != nil {
		return false, err
	}
	for _, ds := range datasets {
		if !d.views[ds] {
			return false, nil
		}
	}
	return true, nil
}
