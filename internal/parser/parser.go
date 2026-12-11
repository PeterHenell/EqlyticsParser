// Package parser turns EverQuest log line bodies into typed events.
package parser

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// ParseLine parses a full log line including its timestamp prefix. The error
// is logline.ErrMalformed for lines without a valid timestamp.
func ParseLine(line string) (model.Event, error) {
	ts, body, err := logline.Split(line)
	if err != nil {
		return model.Event{}, err
	}
	return Parse(ts, body), nil
}

// Parse classifies one line body. It never fails: lines that match no rule
// come back as model.Unknown so they can be counted and kept.
func Parse(ts time.Time, body string) model.Event {
	for i := range rules {
		r := &rules[i]
		if len(r.any) > 0 && !containsAny(body, r.any) {
			continue
		}
		m := r.re.FindStringSubmatch(body)
		if m == nil {
			continue
		}
		ev := model.Event{TS: ts, Type: r.typ, Raw: body}
		g := groups{m: m, idx: indexOf(r.re)}
		ev.Modifiers = parseModifiers(g.s("mod"))
		if r.build(&ev, g) {
			return ev
		}
	}
	return model.Event{TS: ts, Type: model.Unknown, Raw: body}
}

// RuleNames lists the rules in match order (for reports and tests).
func RuleNames() []string {
	out := make([]string, len(rules))
	for i, r := range rules {
		out[i] = r.name
	}
	return out
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// groups gives access to named submatches.
type groups struct {
	m   []string
	idx map[string]int
}

func (g groups) s(name string) string {
	if i, ok := g.idx[name]; ok {
		return strings.TrimSpace(g.m[i])
	}
	return ""
}

var groupIndex = map[*regexp.Regexp]map[string]int{}

func init() {
	for _, r := range rules {
		idx := map[string]int{}
		for i, n := range r.re.SubexpNames() {
			if n != "" {
				idx[n] = i
			}
		}
		groupIndex[r.re] = idx
	}
}

func indexOf(re *regexp.Regexp) map[string]int { return groupIndex[re] }

func setAmount(ev *model.Event, s string) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return false
	}
	ev.Amount, ev.HasAmount = n, true
	return true
}

func atoi(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// self canonicalises the log owner's own name forms.
func self(s string) string {
	switch s {
	case "You", "YOU", "you", "Your", "YOUR", "your", "Yourself", "yourself":
		return model.Self
	}
	return s
}

// reflexive resolves himself/herself/itself to the source.
func reflexive(target, source string) string {
	switch strings.ToLower(target) {
	case "himself", "herself", "itself", "themselves", "themself":
		return source
	}
	return target
}

// missOutcome normalises the text after "but" in a miss line.
func missOutcome(what string) string {
	switch {
	case what == "misses" || what == "miss":
		return "miss"
	case strings.HasSuffix(what, "absorbs the blow"):
		return "absorb"
	case strings.HasSuffix(what, "INVULNERABLE"):
		return "invulnerable"
	}
	for _, k := range []string{"dodge", "parr", "riposte", "block"} {
		if strings.Contains(what, " "+k) {
			if k == "parr" {
				return "parry"
			}
			return k
		}
	}
	return "other"
}

// multiWordModifiers are modifier phrases that must not be split on spaces.
var multiWordModifiers = []string{
	"Wild Rampage", "Double Bow Shot", "Crippling Blow", "Deadly Strike",
	"Finishing Blow", "Lucky Critical", "Slay Undead",
}

// parseModifiers splits "Riposte Strikethrough Critical" or
// "Critical Twincast" or "Strikethrough Double Bow Shot" into phrases.
func parseModifiers(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for s != "" {
		matched := false
		for _, mw := range multiWordModifiers {
			if s == mw || strings.HasPrefix(s, mw+" ") {
				out = append(out, mw)
				s = strings.TrimSpace(s[len(mw):])
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		word, rest, _ := strings.Cut(s, " ")
		out = append(out, word)
		s = rest
	}
	return out
}

// combatAmount spots text that looks like it carries a damage or heal amount.
// Unknown lines matching it are parser gaps.
var combatAmount = regexp.MustCompile(`\d+ (?:points? of|hit points|damage)`)

// LooksLikeCombatAmount reports whether an unparsed body appears to carry a
// damage or heal amount (used by the coverage report).
func LooksLikeCombatAmount(body string) bool { return combatAmount.MatchString(body) }
