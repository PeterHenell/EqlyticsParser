package main

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
	"github.com/PeterHenell/EqlyticsParser/internal/parser"
)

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

// parserChoices lists the -parser values for help texts.
func parserChoices() string {
	s := "auto (by the server in the file name)"
	for _, p := range parser.Parsers() {
		s += ", " + p.ID + " (" + p.Name + ")"
	}
	return s
}

func coverageCmd(r io.Reader, out io.Writer, top int, p *parser.Parser) error {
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
		ev := p.Parse(ts, body)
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
