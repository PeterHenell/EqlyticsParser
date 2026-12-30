package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const triggersJSON = `{"format": 1, "root": {"on": false, "folders": [{"id": "raids", "name": "Raids", "on": true, "triggers": [
  {"id": "dt", "name": "Death Touch", "on": false, "match": "^Cazic-Thule begins casting Death Touch",
   "splash": {"text": "DT!"}, "timer": {"kind": "countdown", "seconds": 45, "again": "restart"}}]}]}}`

func TestTriggersCommand(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.json")
	os.WriteFile(filepath.Join(dir, "triggers.json"), []byte(triggersJSON), 0o644)
	log := filepath.Join(dir, "eqlog_Anamorf_aradune.txt")
	os.WriteFile(log, []byte("[Tue Aug 15 21:00:00 2023] Cazic-Thule begins casting Death Touch.\n[Tue Aug 15 21:01:00 2023] You say, 'hi'\n"), 0o644)
	run := func(ok bool, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		args = append([]string{args[0], "-config", cfg}, args[1:]...)
		if err := triggersCmd(args, &out, &out); (err == nil) != ok {
			t.Fatalf("%v: %v\n%s", args, err, out.String())
		}
		return out.String()
	}
	expect := func(out string, parts ...string) {
		t.Helper()
		for _, p := range parts {
			if !strings.Contains(out, p) {
				t.Errorf("no %q in\n%s", p, out)
			}
		}
	}
	expect(run(true, "test", log), "2023-08-15 21:00:00  Death Touch", "splash  DT!", "timer   Death Touch for 45s", "21:00:45  Death Touch              ended", "1 of 1 triggers fired on 2 lines")
	expect(run(true, "test", "-on", log), "0 of 0 triggers")
	run(true, "on", "-character", "anamorf_aradune", "raids/death touch")
	expect(run(true, "test", "-on", "-quiet", log), "1 of 1 triggers")
	expect(run(true, "list", "-character", "Anamorf_aradune"), "on  raids  Raids/", "on  dt")
	expect(run(true, "list"), "off dt")

	pack := filepath.Join(dir, "raids.eqtriggers")
	run(true, "export", "Raids", pack)
	expect(run(true, "test", "-pack", pack, log), "1 of 1 triggers fired")
	expect(run(true, "import", pack), "0 triggers added, 1 updated")
	run(false, "export", "Nothing", pack)
	run(false, "on", "Raids")
	run(false, "import", log)
	run(false, "dance")
}
