package parser

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

var update = flag.Bool("update", false, "rewrite golden files")

const (
	excerptPath = "../../testdata/sample-excerpt.txt"
	goldenPath  = "../../testdata/sample-excerpt.golden.jsonl"
)

// goldenEvent is the serialised form: the event plus its body text so a
// diff of the golden file is readable on its own.
type goldenEvent struct {
	model.Event
	Line string `json:"line"`
}

// TestGoldenExcerpt parses a few thousand real lines covering every shape
// seen in the 2023 sample log and compares with the checked-in output.
// Regenerate after an intended change with: go test ./internal/parser -update
func TestGoldenExcerpt(t *testing.T) {
	in, err := os.ReadFile(excerptPath)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	counts := map[model.EventType]int{}
	sc := bufio.NewScanner(bytes.NewReader(in))
	for sc.Scan() {
		ev, err := ParseLine(sc.Text())
		if err != nil {
			t.Fatalf("malformed line in excerpt: %q", sc.Text())
		}
		counts[ev.Type]++
		if err := enc.Encode(goldenEvent{ev, ev.Raw}); err != nil {
			t.Fatal(err)
		}
	}
	if *update {
		if err := os.WriteFile(goldenPath, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("%v (run go test -update to create it)", err)
	}
	if !bytes.Equal(out.Bytes(), want) {
		gl, wl := strings.Split(out.String(), "\n"), strings.Split(string(want), "\n")
		shown := 0
		for i := 0; i < len(gl) && i < len(wl) && shown < 10; i++ {
			if gl[i] != wl[i] {
				t.Errorf("line %d\n got  %s\n want %s", i+1, gl[i], wl[i])
				shown++
			}
		}
		if len(gl) != len(wl) {
			t.Errorf("got %d lines, want %d", len(gl), len(wl))
		}
	}
	for _, typ := range []model.EventType{model.Melee, model.SpellDamage, model.DamageShield, model.DoT, model.Heal, model.HoT, model.Miss} {
		if counts[typ] == 0 {
			t.Errorf("excerpt has no %s lines", typ)
		}
	}
	t.Log(fmt.Sprint(counts))
}

// TestNoUnknownAmounts is the phase 1 exit criterion on the excerpt: no line
// that carries a damage or heal amount may end up unparsed.
func TestNoUnknownAmounts(t *testing.T) {
	f, err := os.Open(excerptPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		ev, _ := ParseLine(sc.Text())
		if ev.Type == model.Unknown && combatAmount.MatchString(ev.Raw) {
			t.Errorf("unparsed line with an amount: %s", ev.Raw)
		}
	}
}

func BenchmarkParseExcerpt(b *testing.B) {
	in, err := os.ReadFile(excerptPath)
	if err != nil {
		b.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(in)), "\n")
	b.SetBytes(int64(len(in)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, l := range lines {
			_, _ = ParseLine(l)
		}
	}
}
