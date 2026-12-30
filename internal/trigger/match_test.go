package trigger

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
)

func mustMatch(t *testing.T, p Pattern, character, line string) captures {
	t.Helper()
	m, err := compile(p, character)
	if err != nil {
		t.Fatal(err)
	}
	c, err := m.match(line, strings.ToLower(line))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		name string
		p    Pattern
		line string
		text string // expanded when it matches; "-" = must not match
		want string
	}{
		{"named", Pattern{Match: `^(?P<mob>.+) goes on a RAMPAGE!`}, "High Priest of Ssraeshza goes on a RAMPAGE!", "RAMPAGE: ${mob}", "RAMPAGE: High Priest of Ssraeshza"},
		{"net named", Pattern{Match: `^(?<mob>.+) goes on a (?!walk)`}, "Bob goes on a rampage", "${mob} ${MOB}", "Bob Bob"},
		{"ignores case", Pattern{Match: `^cazic-thule begins`}, "Cazic-Thule begins casting", "x", "x"},
		{"case matters", Pattern{Match: `^cazic-thule`, CaseSensitive: true}, "Cazic-Thule begins", "-", ""},
		{"plain", Pattern{Match: `You (are) hit.`, Plain: true}, "Ouch. you (are) HIT.", "x", "x"},
		{"plain is not an expression", Pattern{Match: `a.c`, Plain: true}, "abc", "-", ""},
		{"character", Pattern{Match: `^{C} says`}, "Anamorf says hi", "${c} {C}", "Anamorf Anamorf"},
		{"other character", Pattern{Match: `^{C} says`}, "Bob says hi", "-", ""},
		{"tokens", Pattern{Match: `^{S1} hits {S2} for {N}`}, "Bob hits a rat for 12 points", "{s1} > ${S2}: {N}", "Bob > a rat: 12"},
		{"class is no token", Pattern{Match: `^\p{N}+\P{N}$`}, "123a", "${0}", "123a"},
		{"unmatched group is empty", Pattern{Match: `^(a)|(b)`}, "bcd", "[${1}${2}]", "[b]"},
		{"unknown name stays", Pattern{Match: `x`}, "x", "${who}", "${who}"},
		// .NET counts named groups after the unnamed ones, in both engines.
		{"numbers in Go", Pattern{Match: `(?P<a>\w)(\w)(?P<b>\w)(\w)`}, "wxyz", "${1}${2}${3}${4}", "xzwy"},
		{"numbers in .NET", Pattern{Match: `(?<a>\w)(\w)(?<b>\w)(\w)(?=$)`}, "wxyz", "${1}${2}${3}${4}", "xzwy"},
	} {
		got := mustMatch(t, c.p, "Anamorf", c.line)
		if (got == nil) != (c.text == "-") {
			t.Errorf("%s: matched %v", c.name, got != nil)
			continue
		}
		if got != nil {
			got["c"] = "Anamorf"
			if s := got.expand(c.text); s != c.want {
				t.Errorf("%s: %q, want %q", c.name, s, c.want)
			}
		}
	}
	if _, err := compile(Pattern{Match: `(`}, ""); err == nil {
		t.Error("a broken expression compiled")
	}
	long := captures{"s": strings.Repeat("é", 1000)}.expand("{S}")
	if n := len([]rune(long)); n != maxShown {
		t.Errorf("long text has %d characters", n)
	}
}

func TestLiteral(t *testing.T) {
	for expr, want := range map[string]string{
		`^(?P<mob>.+) goes on a RAMPAGE!`: " goes on a rampage!",
		`^Your (.+) spell has worn off`:   " spell has worn off",
		`(foo|quux)x?`:                    "foo|quux",
		`(foo|.*)`:                        "",
		`(abc)?de`:                        "de",
		`Cazic-Thule`:                     "cazic-thule",
		`^There (?!are).+ players in x`:   " players in x",
		`a[(?!]bcd(?=[)])ef`:              "bcdef", // the lookahead between them is dropped
		`(ab){2,}`:                        "ab",
	} {
		if got := strings.Join(literals(withoutLooks(expr)), "|"); got != want {
			t.Errorf("literal(%q) = %q, want %q", expr, got, want)
		}
	}
}

// The quick text check must never hide a match.
func TestLiteralAgreesOnLog(t *testing.T) {
	lines := sampleLines(t)
	for _, expr := range []string{
		`^(?P<mob>.+) goes on a RAMPAGE!`, `^{S} hits? {S2} for {N} points?`, `(slain|died)`, `^(You|Your) .+ (spell|damage)`,
		`^(?!You).+ begins casting (?<spell>.+)\.$`, `cazic(-| )?thule`, `^.+ has been slain by (?!Anamorf)\w+`, `a (?=vault)vault`,
	} {
		m, err := compile(Pattern{Match: expr}, "Anamorf")
		if err != nil {
			t.Fatal(err)
		}
		slow := *m
		slow.literals = nil
		n := 0
		for _, l := range lines {
			a, _ := m.match(l, strings.ToLower(l))
			b, _ := slow.match(l, "")
			if (a == nil) != (b == nil) {
				t.Fatalf("%s: literals %q hides %q", expr, m.literals, l)
			}
			if b != nil {
				n++
			}
		}
		t.Logf("%4d matches, literals %q: %s", n, m.literals, expr)
	}
}

func sampleLines(t testing.TB) []string {
	b, err := os.ReadFile("../../testdata/sample-excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for l := range strings.Lines(string(b)) {
		if _, body, err := logline.Split(l); err == nil {
			out = append(out, body)
		}
	}
	return out
}

func TestSlowExpressionStops(t *testing.T) {
	var events []Event
	e := NewEngine(func(ev Event) { events = append(events, ev) })
	bad := &Trigger{ID: "bad", Name: "Bad", Pattern: Pattern{Match: `^(\w+\s?)*(?!x)#$`}}
	good := &Trigger{ID: "good", Name: "Good", Pattern: Pattern{Match: `^aaa`}, Actions: Actions{Splash: &Splash{Text: "hi"}}}
	if err := e.Load([]*Trigger{bad, good}, ""); err != nil {
		t.Fatal(err)
	}
	line := strings.Repeat("a", 60) + "#!"
	start := time.Now()
	for range 10 {
		e.Line(line, time.Now())
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("10 lines took %v", d)
	}
	n, problems := e.State()
	if n != 1 || len(problems) != 1 || problems[0].Trigger != "bad" {
		t.Errorf("state = %d, %+v", n, problems)
	}
	if len(events) != 10 {
		t.Errorf("the good trigger fired %d times", len(events))
	}
}

func BenchmarkLine200(b *testing.B) {
	lines := sampleLines(b)
	var ts []*Trigger
	for i := range 200 {
		w := []string{`^{S} begins casting Spell%d`, `^(?!You).+ is hit by blow%d`, `^Your (?P<x>.+)%d spell has worn off`, `(slain|died).*%d$`}[i%4]
		ts = append(ts, &Trigger{ID: NewID(), Name: "x", Pattern: Pattern{Match: strings.ReplaceAll(w, "%d", string(rune('a'+i%26)))}})
	}
	e := NewEngine(func(Event) {})
	if err := e.Load(ts, "Anamorf"); err != nil {
		b.Fatal(err)
	}
	i := 0
	for b.Loop() {
		e.Line(lines[i%len(lines)], time.Time{})
		i++
	}
}

func TestPrepare(t *testing.T) {
	say := func(s string) *Actions { return &Actions{Speech: &Speech{Text: s}, Sound: &Sound{File: "a.wav"}} }
	phrases, files := Prepare([]*Trigger{
		{Actions: *say("{C}, run"), Timer: &Timer{Warn: say("soon"), End: say("${mob} is up")}},
		{Actions: *say("soon")},
	}, "Bob")
	if want := []string{"Bob, run", "soon"}; !slices.Equal(phrases, want) {
		t.Errorf("phrases %q, want %q", phrases, want)
	}
	if !slices.Equal(files, []string{"a.wav"}) {
		t.Errorf("files %q", files)
	}
}
