package server

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestLogSearch(t *testing.T) {
	s, ts, dir := newTestServer(t)
	if res, _ := do(t, "GET", ts.URL+"/api/log/search?q=rat", "", nil); res.StatusCode != 409 {
		t.Errorf("no log set: %v", res.Status)
	}
	log := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	other := filepath.Join(dir, "eqlog_Ann_xegony.txt")
	secret := filepath.Join(dir, "secret.txt")
	for p, text := range map[string]string{log: "Bob hits a rat", other: "Ann hits a rat", secret: "a rat"} {
		os.WriteFile(p, []byte("[Tue Aug 15 21:00:00 2023] "+text+"\n"), 0o644)
	}
	s.cfg.LogPath = log
	first := func(query string) (int, string, map[string]any) {
		res, m := do(t, "GET", ts.URL+"/api/log/search?"+query, "", nil)
		if ms, _ := m["matches"].([]any); len(ms) > 0 {
			l := ms[0].(map[string]any)
			return res.StatusCode, l["text"].(string), l
		}
		return res.StatusCode, "", nil
	}
	code, text, line := first("q=RAT")
	if code != 200 || text != "Bob hits a rat" || line["ts"] != "2023-08-15T21:00:00Z" {
		t.Errorf("configured log: %d %v", code, line)
	}
	if code, text, _ := first("q=rat&log=" + url.QueryEscape(other)); code != 200 || text != "Ann hits a rat" {
		t.Errorf("other log: %d %q", code, text)
	}
	if code, _, _ := first("q=rat&log=" + url.QueryEscape(secret)); code != 400 {
		t.Errorf("a file that is not a log was read: %d", code)
	}
	if code, _, _ := first("q="); code != 400 {
		t.Errorf("empty query: %d", code)
	}
	res, m := do(t, "GET", ts.URL+"/api/log/context?file=eqlog_Bob_xegony.txt&offset=0", "", nil)
	if lines, _ := m["lines"].([]any); res.StatusCode != 200 || len(lines) != 1 || m["index"].(float64) != 0 {
		t.Errorf("context: %v %v", res.Status, m)
	}
	if res, _ := do(t, "GET", ts.URL+"/api/log/context?file=secret.txt&offset=0", "", nil); res.StatusCode != 404 {
		t.Errorf("context of another file: %v", res.Status)
	}
}
