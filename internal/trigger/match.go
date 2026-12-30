package trigger

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dlclark/regexp2"
)

// matchTimeout stops a .NET expression that backtracks without end. Go's own
// engine takes time in proportion to the line and needs no limit.
const matchTimeout = 20 * time.Millisecond

func init() { regexp2.SetTimeoutCheckPeriod(5 * time.Millisecond) }

// matcher is a compiled Pattern.
type matcher struct {
	literals []string // lower case; every matching line contains one of them
	re       *regexp.Regexp
	names    []string // for re: the .NET name or number of each group
	net      *regexp2.Regexp
}

// captures is what an expression captured, by name and by number.
type captures map[string]string

var tokenRe = regexp.MustCompile(`(\\[pP])?\{(?:([Cc])|([SsNn])(\d*))\}`)

// expression replaces the GINA tokens in a Pattern.
func (p Pattern) expression(character string) string {
	name := `\w+`
	if character != "" {
		name = regexp.QuoteMeta(character)
	}
	if p.Plain {
		// Only {C} means something in plain text.
		parts := regexp.MustCompile(`\{[Cc]\}`).Split(p.Match, -1)
		for i := range parts {
			parts[i] = regexp.QuoteMeta(parts[i])
		}
		return strings.Join(parts, name)
	}
	used := map[string]bool{}
	return tokenRe.ReplaceAllStringFunc(p.Match, func(tok string) string {
		m := tokenRe.FindStringSubmatch(tok)
		switch {
		case m[1] != "": // \p{N} is a character class
			return tok
		case m[2] != "":
			return name
		}
		kind, group := `.+`, strings.ToUpper(m[3])+m[4]
		if strings.EqualFold(m[3], "n") {
			kind = `\d+`
		}
		if used[group] {
			return `(?:` + kind + `)`
		}
		used[group] = true
		return `(?P<` + group + `>` + kind + `)`
	})
}

func compile(p Pattern, character string) (*matcher, error) {
	expr := p.expression(character)
	flags := "(?i)"
	if p.CaseSensitive {
		flags = ""
	}
	if re, err := regexp.Compile(flags + expr); err == nil {
		return &matcher{re: re, names: netNames(re), literals: literals(expr)}, nil
	}
	// .NET writes named groups (?<name>).
	opt := regexp2.RegexOptions(regexp2.IgnoreCase)
	if p.CaseSensitive {
		opt = regexp2.None
	}
	net, err := regexp2.Compile(strings.ReplaceAll(expr, "(?P<", "(?<"), opt)
	if err != nil {
		return nil, fmt.Errorf("the expression is not valid: %w", err)
	}
	net.MatchTimeout = matchTimeout
	return &matcher{net: net, literals: literals(withoutLooks(expr))}, nil
}

// netNames gives re's groups the numbers .NET would: unnamed groups first,
// then the named ones. ${1} then means the same in both engines.
func netNames(re *regexp.Regexp) []string {
	names := re.SubexpNames()
	out := make([]string, len(names))
	n := 0
	for i := 1; i < len(names); i++ {
		if names[i] == "" {
			n++
			out[i] = strconv.Itoa(n)
		}
	}
	return out
}

var errTimeout = errors.New("the expression takes too long")

// match tests a line; lower is the line in lower case. It returns nil when
// the line does not match.
func (m *matcher) match(line, lower string) (captures, error) {
	if len(m.literals) > 0 && !slices.ContainsFunc(m.literals, func(l string) bool { return strings.Contains(lower, l) }) {
		return nil, nil
	}
	if m.re != nil {
		loc := m.re.FindStringSubmatchIndex(line)
		if loc == nil {
			return nil, nil
		}
		c := captures{"0": line[loc[0]:loc[1]]}
		named := 0
		for _, n := range m.names[1:] {
			if n != "" {
				named++
			}
		}
		for i, name := range m.re.SubexpNames()[1:] {
			text := ""
			if s := loc[2*i+2]; s >= 0 {
				text = line[s:loc[2*i+3]]
			}
			if name == "" {
				c[m.names[i+1]] = text
				continue
			}
			named++
			c[strconv.Itoa(named)] = text
			c[strings.ToLower(name)] = text
		}
		return c, nil
	}
	r, err := m.net.FindStringMatch(line)
	if err != nil {
		return nil, errTimeout
	}
	if r == nil {
		return nil, nil
	}
	c := captures{"0": r.String()}
	for i, g := range r.Groups() {
		if i == 0 {
			continue
		}
		c[strconv.Itoa(m.net.GroupNumberFromName(g.Name))] = g.String()
		c[strings.ToLower(g.Name)] = g.String()
	}
	return c, nil
}

var textRe = regexp.MustCompile(`\$\{(\w+)\}|\{([Cc]|[SsNn]\d*)\}`)

// maxShown caps a text after what was captured is filled in.
const maxShown = 300

// expand fills captured text into an action's text. A name the expression
// does not capture is left as written, so the mistake shows.
func (c captures) expand(text string) string {
	out := textRe.ReplaceAllStringFunc(text, func(ref string) string {
		m := textRe.FindStringSubmatch(ref)
		if v, ok := c[strings.ToLower(m[1]+m[2])]; ok {
			return v
		}
		return ref
	})
	if r := []rune(out); len(r) > maxShown {
		out = string(r[:maxShown-1]) + "…"
	}
	return out
}

// literals returns lower-case texts of which every line matching expr contains
// at least one, or nil. Looking for them first skips the expression for nearly
// every line.
func literals(expr string) []string {
	re, err := syntax.Parse("(?i)"+expr, syntax.Perl)
	if err != nil {
		return nil
	}
	return required(re)
}

// maxLiterals keeps the quick check quick.
const maxLiterals = 8

func required(re *syntax.Regexp) []string {
	switch re.Op {
	case syntax.OpLiteral:
		return []string{strings.ToLower(string(re.Rune))}
	case syntax.OpCapture, syntax.OpPlus:
		return required(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min > 0 {
			return required(re.Sub[0])
		}
	case syntax.OpAlternate:
		var all []string
		for _, s := range re.Sub {
			r := required(s)
			if r == nil || len(all)+len(r) > maxLiterals {
				return nil
			}
			all = append(all, r...)
		}
		return all
	case syntax.OpConcat:
		var best []string
		better := func(r []string) {
			if shortest(r) > shortest(best) {
				best = r
			}
		}
		run := ""
		for _, s := range re.Sub {
			if s.Op == syntax.OpLiteral { // next to each other in the line
				run += required(s)[0]
				better([]string{run})
				continue
			}
			run = ""
			better(required(s))
		}
		return best
	}
	return nil
}

func shortest(texts []string) int {
	if len(texts) == 0 {
		return 0
	}
	return len(slices.MinFunc(texts, func(a, b string) int { return len(a) - len(b) }))
}

// withoutLooks removes lookaheads and lookbehinds. What is left accepts at
// least the same lines, and Go can parse it.
func withoutLooks(expr string) string {
	var out strings.Builder
	for i := 0; i < len(expr); {
		rest := expr[i:]
		switch {
		case rest[0] == '\\' && len(rest) > 1:
			out.WriteString(rest[:2])
			i += 2
		case rest[0] == '[':
			n := classEnd(rest)
			out.WriteString(rest[:n])
			i += n
		case strings.HasPrefix(rest, "(?=") || strings.HasPrefix(rest, "(?!") || strings.HasPrefix(rest, "(?<=") || strings.HasPrefix(rest, "(?<!"):
			i += groupEnd(rest)
		case strings.HasPrefix(rest, "(?>"):
			out.WriteString("(?:")
			i += 3
		default:
			out.WriteByte(rest[0])
			i++
		}
	}
	return out.String()
}

// classEnd is the length of the character class s starts with.
func classEnd(s string) int {
	i := 1
	if i < len(s) && s[i] == '^' {
		i++
	}
	if i < len(s) && s[i] == ']' {
		i++
	}
	for ; i < len(s); i++ {
		if s[i] == '\\' {
			i++
		} else if s[i] == ']' {
			return i + 1
		}
	}
	return len(s)
}

// groupEnd is the length of the group s starts with.
func groupEnd(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			i += classEnd(s[i:]) - 1
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

// Prepare returns what can be made ready before the triggers fire: spoken
// texts that are always the same, and the names of sound files.
func Prepare(triggers []*Trigger, character string) (phrases, files []string) {
	c := captures{"c": character}
	for _, t := range triggers {
		for _, a := range t.actions() {
			if a.Sound != nil && a.Sound.File != "" && !slices.Contains(files, a.Sound.File) {
				files = append(files, a.Sound.File)
			}
			if a.Speech == nil {
				continue
			}
			if text := c.expand(a.Speech.Text); !textRe.MatchString(text) && !slices.Contains(phrases, text) {
				phrases = append(phrases, text)
			}
		}
	}
	return phrases, files
}
