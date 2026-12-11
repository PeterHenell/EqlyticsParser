package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
	store "github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// queryCmd implements "eqlytics query".
func queryCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("query", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", "data", "data folder written by parse -out")
	format := fs.String("format", "table", "output format: table, csv or json")
	fs.Usage = func() {
		fmt.Fprintln(stderr, `usage: eqlytics query [-data DIR] [-format table|csv|json] "<sql>"

Views: events, unparsed, combats, encounters, players (plus the partition
columns character, server and date). Example:

  eqlytics query "SELECT source_owner, sum(amount) AS dmg FROM events
                  WHERE encounter_id = 812345 AND event_type IN ('melee','spell_damage','dot','damage_shield','proc')
                  GROUP BY 1 ORDER BY 2 DESC LIMIT 10"

flags:`)
		fs.PrintDefaults()
	}
	var sqlParts []string
	for {
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		sqlParts, args = append(sqlParts, fs.Arg(0)), fs.Args()[1:]
	}
	query := strings.TrimSpace(strings.Join(sqlParts, " "))
	if query == "" {
		fs.Usage()
		return errors.New("query: missing SQL")
	}
	db, err := duck.Open(*data)
	if err != nil {
		return err
	}
	defer db.Close()
	res, err := db.Query(context.Background(), query)
	if err != nil {
		return err
	}
	return printResult(stdout, res, *format)
}

func printResult(w io.Writer, res *duck.Result, format string) error {
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		for _, row := range res.Rows {
			m := make(map[string]any, len(row))
			for i, c := range res.Columns {
				m[c] = row[i]
			}
			if err := enc.Encode(m); err != nil {
				return err
			}
		}
		return nil
	case "csv":
		cw := csv.NewWriter(w)
		cw.Write(res.Columns)
		for _, row := range res.Rows {
			rec := make([]string, len(row))
			for i, v := range row {
				rec[i] = cell(v)
			}
			cw.Write(rec)
		}
		cw.Flush()
		return cw.Error()
	case "table":
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, strings.Join(res.Columns, "\t"))
		for _, row := range res.Rows {
			rec := make([]string, len(row))
			for i, v := range row {
				rec[i] = cell(v)
			}
			fmt.Fprintln(tw, strings.Join(rec, "\t"))
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		_, err := fmt.Fprintf(w, "(%d rows)\n", len(res.Rows))
		return err
	}
	return fmt.Errorf("query: unknown format %q", format)
}

func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case time.Time:
		if x.Hour() == 0 && x.Minute() == 0 && x.Second() == 0 {
			return x.Format("2006-01-02")
		}
		return x.Format("2006-01-02 15:04:05")
	case []byte:
		return string(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = cell(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return fmt.Sprint(v)
}

// compactCmd implements "eqlytics compact".
func compactCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("compact", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", "data", "data folder written by parse -out")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := store.Compact(*data)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "merged %d files into %d (%d partitions)\n", st.FilesIn, st.FilesOut, st.Partitions)
	return nil
}
