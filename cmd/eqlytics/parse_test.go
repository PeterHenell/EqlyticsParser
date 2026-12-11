package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func records(t *testing.T, out string) map[string][]map[string]any {
	t.Helper()
	m := map[string][]map[string]any{}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if l == "" {
			continue
		}
		var r map[string]any
		if err := json.Unmarshal([]byte(l), &r); err != nil {
			t.Fatalf("bad json %q: %v", l, err)
		}
		k := r["record"].(string)
		m[k] = append(m[k], r)
	}
	return m
}

func TestParseCmdResume(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	state := filepath.Join(dir, "state.json")
	os.WriteFile(logPath, []byte(
		"[Tue Aug 15 21:00:00 2023] You slash a rat for 10 points of damage.\r\n"+
			"[Tue Aug 15 21:00:01 2023] a rat has been slain by You!\r\n"), 0o644)

	var out, errb bytes.Buffer
	if err := parseCmd([]string{logPath, "-state", state}, &out, &errb); err != nil {
		t.Fatal(err, errb.String())
	}
	r := records(t, out.String())
	if len(r["event"]) != 2 || len(r["combat_end"]) != 1 || len(r["encounter"]) != 1 {
		t.Fatalf("first run records: %v", out.String())
	}
	ev := r["event"][0]
	if ev["source"] != "Bob" || ev["server"] != "xegony" || ev["line_no"].(float64) != 1 || ev["combat_id"].(float64) != 1 {
		t.Errorf("event %v", ev)
	}

	f, _ := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("[Tue Aug 15 21:05:00 2023] You slash a snake for 7 points of damage.\r\n")
	f.Close()
	out.Reset()
	if err := parseCmd([]string{"-state", state, logPath}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	r = records(t, out.String())
	if len(r["event"]) != 1 || r["event"][0]["line_no"].(float64) != 3 {
		t.Fatalf("resumed run: %v", out.String())
	}
}

func TestParseOutAndQuery(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	data := filepath.Join(dir, "data")
	os.WriteFile(logPath, []byte(
		"[Tue Aug 15 21:00:00 2023] You slash a rat for 10 points of damage.\r\n"+
			"[Tue Aug 15 21:00:01 2023] You slash a rat for 5 points of damage. (Critical)\r\n"+
			"[Tue Aug 15 21:00:02 2023] something nobody parses\r\n"+
			"[Tue Aug 15 21:00:03 2023] a rat has been slain by You!\r\n"), 0o644)
	var out, errb bytes.Buffer
	if err := parseCmd([]string{"-out", data, logPath}, &out, &errb); err != nil {
		t.Fatal(err, errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("-out printed NDJSON by default: %s", out.String())
	}
	out.Reset()
	if err := queryCmd([]string{"-data", data, "-format", "csv",
		"SELECT sum(amount) AS dmg, (SELECT count(*) FROM unparsed) AS unp, (SELECT killed FROM combats) AS killed FROM events WHERE source = 'Bob'"}, &out, &errb); err != nil {
		t.Fatal(err, errb.String())
	}
	if got := strings.TrimSpace(out.String()); got != "dmg,unp,killed\n15,1,true" {
		t.Errorf("query output %q", got)
	}
}
