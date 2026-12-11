// Command eqlytics parses EverQuest combat logs.
//
//	eqlytics parse [flags] <log>      enriched events and fights as NDJSON,
//	                                  or Parquet files with -out DIR
//	eqlytics query [-data DIR] "<sql>" run SQL (DuckDB) over the Parquet files
//	eqlytics compact [-data DIR]      merge small Parquet files
//	eqlytics serve [flags]            local web server with live metrics
//	eqlytics coverage <log> [top]     parser coverage report: counts per event
//	                                  type, unrecognised lines and their shapes
//
// Run "eqlytics <command> -h" for flags.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "parse":
		err = parseCmd(os.Args[2:], os.Stdout, os.Stderr)
	case "query":
		err = queryCmd(os.Args[2:], os.Stdout, os.Stderr)
	case "compact":
		err = compactCmd(os.Args[2:], os.Stdout, os.Stderr)
	case "serve":
		err = serveCmd(os.Args[2:], os.Stdout, os.Stderr)
	case "coverage":
		if len(os.Args) < 3 {
			usage()
		}
		top := 40
		if len(os.Args) > 3 {
			fmt.Sscan(os.Args[3], &top)
		}
		err = withFile(os.Args[2], func(r io.Reader) error { return coverageCmd(r, os.Stdout, top) })
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "eqlytics:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: eqlytics parse|query|compact|serve|coverage ... (eqlytics <command> -h for help)")
	os.Exit(2)
}

func withFile(path string, f func(io.Reader) error) error {
	fh, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	return f(fh)
}

func newScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	return sc
}
