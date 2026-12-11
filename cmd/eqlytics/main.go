// Command eqlytics parses EverQuest combat logs.
//
// Phase 1 subcommands:
//
//	eqlytics parse <log>      print one JSON event per line (NDJSON)
//	eqlytics coverage <log>   parser coverage report: counts per event type,
//	                          unrecognised lines and their most common shapes
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
	"github.com/PeterHenell/EqlyticsParser/internal/parser"
)

func main() {
	if len(os.Args) < 3 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "parse":
		err = withFile(os.Args[2], parseCmd)
	case "coverage":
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
	fmt.Fprintln(os.Stderr, "usage: eqlytics parse <log> | eqlytics coverage <log> [top]")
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

func parseCmd(r io.Reader) error {
	sc := newScanner(r)
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	enc := json.NewEncoder(w)
	line := 0
	for sc.Scan() {
		line++
		ev, err := parser.ParseLine(sc.Text())
		if err != nil {
			fmt.Fprintf(os.Stderr, "line %d: skipped malformed line\n", line)
			continue
		}
		if err := enc.Encode(struct {
			Line int `json:"line"`
			model.Event
			Raw string `json:"raw"`
		}{line, ev, ev.Raw}); err != nil {
			return err
		}
	}
	return sc.Err()
}

var (
	digits  = regexp.MustCompile(`\d+`)
	hasAmt  = regexp.MustCompile(`\d`)
	capWord = regexp.MustCompile("\\b[A-Z][a-z`'\\-]+(?: [A-Z][a-z`'\\-]+)*")
)

// shape reduces a line body to a rough template for grouping.
func shape(body string) string {
	s := digits.ReplaceAllString(body, "N")
	return capWord.ReplaceAllString(s, "X")
}

func coverageCmd(r io.Reader, out io.Writer, top int) error {
	sc := newScanner(r)
	counts := map[model.EventType]int{}
	shapes := map[string]int{}
	examples := map[string]string{}
	var total, malformed, unknownWithDigits, unknownCombat int
	start := time.Now()
	for sc.Scan() {
		total++
		ts, body, err := logline.Split(sc.Text())
		if err != nil {
			malformed++
			continue
		}
		ev := parser.Parse(ts, body)
		counts[ev.Type]++
		if ev.Type == model.Unknown {
			if hasAmt.MatchString(body) {
				unknownWithDigits++
			}
			if parser.LooksLikeCombatAmount(body) {
				unknownCombat++
			}
			s := shape(body)
			shapes[s]++
			if _, ok := examples[s]; !ok {
				examples[s] = body
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	elapsed := time.Since(start)

	fmt.Fprintf(out, "lines %d, malformed %d, parsed in %s\n\n", total, malformed, elapsed.Round(time.Millisecond))
	type kv struct {
		k string
		v int
	}
	var types []kv
	for k, v := range counts {
		types = append(types, kv{string(k), v})
	}
	sort.Slice(types, func(i, j int) bool { return types[i].v > types[j].v })
	for _, t := range types {
		fmt.Fprintf(out, "%-14s %9d %6.2f%%\n", t.k, t.v, 100*float64(t.v)/float64(total))
	}
	fmt.Fprintf(out, "\nunknown lines containing digits: %d\nunknown lines with a damage/heal amount: %d\n\ntop unknown shapes:\n", unknownWithDigits, unknownCombat)
	var sh []kv
	for k, v := range shapes {
		sh = append(sh, kv{k, v})
	}
	sort.Slice(sh, func(i, j int) bool { return sh[i].v > sh[j].v || sh[i].v == sh[j].v && sh[i].k < sh[j].k })
	for i := 0; i < len(sh) && i < top; i++ {
		fmt.Fprintf(out, "%7d  %s\n         e.g. %s\n", sh[i].v, strings.TrimSpace(sh[i].k), examples[sh[i].k])
	}
	return nil
}
