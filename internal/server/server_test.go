package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/ingest"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
	parquetstore "github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	// Keep the first-run default data folder inside the test.
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "local"))
	s, err := New(filepath.Join(dir, "cfg", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.hub.Interval = 20 * time.Millisecond
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(func() { s.tailer.Stop(); ts.Close() })
	return s, ts, dir
}

func do(t *testing.T, method, url, body string, hdr map[string]string) (*http.Response, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var m map[string]any
	json.NewDecoder(res.Body).Decode(&m)
	return res, m
}

func TestConfigAndGuard(t *testing.T) {
	s, ts, dir := newTestServer(t)
	logPath := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	os.WriteFile(logPath, []byte("[Tue Aug 15 21:00:00 2023] You slash a rat for 10 points of damage.\n"), 0o644)

	res, m := do(t, "GET", ts.URL+"/api/config", "", nil)
	if res.StatusCode != 200 || m["combat_gap_s"].(float64) != 15 {
		t.Fatalf("defaults %v %v", res.Status, m)
	}
	body, _ := json.Marshal(Config{LogPath: logPath, CombatGapS: 20})
	if res, m = do(t, "PUT", ts.URL+"/api/config", string(body), nil); res.StatusCode != 200 {
		t.Fatalf("put %v %v", res.Status, m)
	}
	if c, _ := LoadConfig(s.ConfigPath); c.LogPath != logPath || c.CombatGapS != 20 {
		t.Errorf("saved %+v", c)
	}
	if res, _ = do(t, "PUT", ts.URL+"/api/config", `{"parser":"nope"}`, nil); res.StatusCode != 400 {
		t.Errorf("unknown parser accepted: %v", res.Status)
	}
	if res, m = do(t, "PUT", ts.URL+"/api/config", `{"parser":"ratquest-emu"}`, nil); res.StatusCode != 200 || m["parser"] != "ratquest-emu" {
		t.Errorf("parser not saved: %v %v", res.Status, m)
	}
	res, err := http.Get(ts.URL + "/api/parsers")
	if err != nil {
		t.Fatal(err)
	}
	var parsers []struct{ ID, Name string }
	json.NewDecoder(res.Body).Decode(&parsers)
	res.Body.Close()
	if len(parsers) < 2 || parsers[0].ID != "live" || parsers[1].Name != "Ratquest emu parser" {
		t.Errorf("parsers %+v", parsers)
	}
	if res, _ = do(t, "PUT", ts.URL+"/api/config", `{"log_path":"/nope.txt"}`, nil); res.StatusCode != 400 {
		t.Errorf("bad path accepted: %v", res.Status)
	}
	// Cross-site write and foreign Host are refused.
	if res, _ = do(t, "POST", ts.URL+"/api/tail/stop", "", map[string]string{"Origin": "https://evil.example"}); res.StatusCode != 403 {
		t.Errorf("foreign origin: %v", res.Status)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
	req.Host = "evil.example"
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 403 {
		t.Errorf("foreign host: %v", res.Status)
	}
	// Log discovery.
	_, m = do(t, "GET", ts.URL+"/api/logs?dir="+dir, "", nil)
	if logs := m["logs"].([]any); len(logs) != 1 || logs[0].(map[string]any)["character"] != "Bob" {
		t.Errorf("logs %v", m)
	}
	// The page is served.
	if res, err := http.Get(ts.URL + "/"); err != nil || res.StatusCode != 200 {
		t.Errorf("index %v %v", res, err)
	}
}

func TestTailAndLiveStream(t *testing.T) {
	s, ts, dir := newTestServer(t)
	go s.hub.Run(t.Context())
	logPath := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	os.WriteFile(logPath, []byte("[Tue Aug 15 21:00:00 2023] You slash a rat for 10 points of damage.\n"), 0o644)

	res, m := do(t, "POST", ts.URL+"/api/tail/start", `{"log_path":"`+filepath.ToSlash(logPath)+`"}`,
		map[string]string{"Origin": ts.URL, "Content-Type": "application/json"})
	if res.StatusCode != 200 {
		t.Fatalf("start %v %v", res.Status, m)
	}
	resp, err := http.Get(ts.URL + "/api/live")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	// Append a line; a later snapshot must show both hits by Bob.
	f, _ := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("[Tue Aug 15 21:00:01 2023] You slash a rat for 5 points of damage.\n")
	f.Close()

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	deadline := time.Now().Add(5 * time.Second)
	var last []byte
	for sc.Scan() && time.Now().Before(deadline) {
		line := sc.Bytes()
		if !bytes.HasPrefix(line, []byte("data: ")) {
			continue
		}
		last = append(last[:0], line...)
		var snap LiveSnapshot
		if err := json.Unmarshal(line[6:], &snap); err != nil {
			t.Fatal(err)
		}
		// The log's timestamps are years old, so the tailer may close the
		// first fight as soon as it is caught up; session totals cover both.
		if d := snap.Session.Damage; len(d) == 1 && d[0].Total == 15 {
			if d[0].Actor != "Bob" || snap.Status.State != "tailing" || snap.Status.Character != "Bob" {
				t.Fatalf("session %+v status %+v", d, snap.Status)
			}
			return
		}
	}
	t.Fatalf("never saw the appended hit in the live stream; last %s", last)
}

func TestImportAndVersion(t *testing.T) {
	s, ts, dir := newTestServer(t)
	logPath := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	os.WriteFile(logPath, []byte("x\n"), 0o644)
	settings := filepath.Join(dir, "settings.json")
	b, _ := json.Marshal(map[string]any{"logfile_path": logPath, "seconds_between_combats": 25, "batch_size": 1000, "output_folder": "output"})
	os.WriteFile(settings, b, 0o644)
	res, m := do(t, "POST", ts.URL+"/api/config/import", `{"path":"`+filepath.ToSlash(settings)+`"}`, nil)
	if res.StatusCode != 200 || m["log_path"] != logPath || m["combat_gap_s"].(float64) != 25 {
		t.Fatalf("import %v %v", res.Status, m)
	}
	if c, _ := LoadConfig(s.ConfigPath); c.CombatGapS != 25 {
		t.Errorf("not saved: %+v", c)
	}
	if res, _ := do(t, "POST", ts.URL+"/api/config/import", `{"path":"/nope/settings.json"}`, nil); res.StatusCode != 400 {
		t.Errorf("missing file: %v", res.Status)
	}
	if res, m := do(t, "GET", ts.URL+"/api/version", "", nil); res.StatusCode != 200 || m["version"] == "" {
		t.Errorf("version %v %v", res.Status, m)
	}
}

func TestListenLoopbackOnly(t *testing.T) {
	if _, err := Listen("0.0.0.0:0"); err == nil {
		t.Error("0.0.0.0 accepted")
	}
	ln, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
}

func TestReplay(t *testing.T) {
	s, ts, dir := newTestServer(t)
	go s.hub.Run(t.Context())
	src := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	os.WriteFile(src, []byte(strings.Join([]string{
		"[Tue Aug 15 21:00:00 2023] You slash a rat for 10 points of damage.",
		"[Tue Aug 15 21:00:03 2023] You slash a rat for 5 points of damage.",
		"[Tue Aug 15 21:00:04 2023] a rat has been slain by Bob!",
		"",
	}, "\n")), 0o644)
	res, m := do(t, "POST", ts.URL+"/api/replay/start", `{"log_path":"`+filepath.ToSlash(src)+`","speed":100}`, nil)
	if res.StatusCode != 200 || m["replay"] == nil {
		t.Fatalf("start %v %v", res.Status, m)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap := s.snapshot()
		if len(snap.Recent) == 1 && snap.Status.Replay.Done {
			if r := snap.Recent[0]; r.DamageDealt != 15 || r.Kills != 1 || snap.Status.Character != "Bob" {
				t.Fatalf("recent %+v status %+v", r, snap.Status)
			}
			// Stopping removes the temporary copy.
			copyPath := snap.Status.LogPath
			do(t, "POST", ts.URL+"/api/tail/stop", "", nil)
			if _, err := os.Stat(copyPath); !os.IsNotExist(err) {
				t.Errorf("replay copy left behind: %v", err)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("replay did not finish: %+v", s.snapshot().Status)
}

func TestAnalyticsEndpoints(t *testing.T) {
	_, ts, dir := newTestServer(t)
	// A new install stores data by default; with no data folder there is
	// nothing to analyse.
	if res, m := do(t, "GET", ts.URL+"/api/analytics/encounters", "", nil); res.StatusCode != 200 || m["total"].(float64) != 0 {
		t.Fatalf("default data folder: %v %v", res.Status, m)
	}
	do(t, "PUT", ts.URL+"/api/config", `{"combat_gap_s":15}`, nil)
	if res, m := do(t, "GET", ts.URL+"/api/analytics/encounters", "", nil); res.StatusCode != http.StatusConflict {
		t.Fatalf("without data folder: %v %v", res.Status, m)
	}
	in, err := os.ReadFile("../../testdata/sample-excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "eqlog_Anamorf_aradune.txt")
	os.WriteFile(logPath, in, 0o644)
	data := filepath.Join(dir, "data")
	if _, err := ingest.Run(t.Context(), ingest.Options{Path: logPath, Data: data}); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(Config{DataDir: data, CombatGapS: 15})
	if res, m := do(t, "PUT", ts.URL+"/api/config", string(body), nil); res.StatusCode != 200 {
		t.Fatalf("config %v %v", res.Status, m)
	}
	res, m := do(t, "GET", ts.URL+"/api/analytics/encounters?min_duration=5", "", nil)
	rows, _ := m["rows"].([]any)
	if res.StatusCode != 200 || len(rows) == 0 {
		t.Fatalf("encounters %v %v", res.Status, m)
	}
	first := rows[0].(map[string]any)
	q := "?log_id=" + first["log_id"].(string) + "&id=" + strconv.FormatInt(int64(first["id"].(float64)), 10)
	if res, m := do(t, "GET", ts.URL+"/api/analytics/encounter"+q, "", nil); res.StatusCode != 200 || m["timeline"] == nil {
		t.Errorf("detail %v", res.Status)
	}
	if res, _ := do(t, "GET", ts.URL+"/api/analytics/encounter?log_id=x&id=1", "", nil); res.StatusCode != 404 {
		t.Errorf("unknown encounter %v", res.Status)
	}
	if res, _ := do(t, "POST", ts.URL+"/api/analytics/sql", `{"sql":"SELECT count(*) AS n FROM events"}`, nil); res.StatusCode != 200 {
		t.Errorf("sql %v", res.Status)
	}
	if res, m := do(t, "POST", ts.URL+"/api/analytics/sql", `{"sql":"DROP VIEW events"}`, nil); res.StatusCode != 400 {
		t.Errorf("drop accepted: %v %v", res.Status, m)
	}
	for _, p := range []string{"overview", "actors", "coverage", "trend?actor=Anamorf"} {
		if res, _ := do(t, "GET", ts.URL+"/api/analytics/"+p, "", nil); res.StatusCode != 200 {
			t.Errorf("%s: %v", p, res.Status)
		}
	}
}

// The Quit button: POST /api/shutdown ends Serve promptly, even with a live
// stream open, and only when the custom header is present.
func TestShutdown(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "local"))
	s, err := New(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(t.Context(), ln) }()
	base := "http://" + ln.Addr().String()

	sse, err := http.Get(base + "/api/live")
	if err != nil {
		t.Fatal(err)
	}
	defer sse.Body.Close()

	if res, _ := do(t, "POST", base+"/api/shutdown", "", nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("without header: %d, want 403", res.StatusCode)
	}
	if res, _ := do(t, "POST", base+"/api/shutdown", "", map[string]string{"X-Eqlytics-Quit": "1", "Origin": "https://evil.example"}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin: %d, want 403", res.StatusCode)
	}
	select {
	case <-done:
		t.Fatal("server stopped on a rejected request")
	case <-time.After(50 * time.Millisecond):
	}
	res, body := do(t, "POST", base+"/api/shutdown", "", map[string]string{"X-Eqlytics-Quit": "1", "Origin": base})
	if res.StatusCode != http.StatusOK || body["stopping"] != true {
		t.Fatalf("shutdown: %d %v", res.StatusCode, body)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after shutdown")
	}
}

// The update endpoints: status, a manual check, and an install that needs
// the custom header and refuses when there is nothing installable.
func TestUpdateEndpoints(t *testing.T) {
	s, ts, _ := newTestServer(t)
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://example.invalid/r","assets":[]}`))
	}))
	defer gh.Close()
	s.Updates.API = gh.URL

	if res, m := do(t, "GET", ts.URL+"/api/update", "", nil); res.StatusCode != 200 || m["current"] == "" || m["available"] != false {
		t.Fatalf("status: %d %v", res.StatusCode, m)
	}
	res, m := do(t, "POST", ts.URL+"/api/update/check", "", nil)
	if res.StatusCode != 200 || m["latest"] != "v9.9.9" || m["available"] != true || m["can_install"] != false {
		t.Fatalf("check: %d %v", res.StatusCode, m)
	}
	if res, _ := do(t, "POST", ts.URL+"/api/update/install", "", nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("install without header: %d, want 403", res.StatusCode)
	}
	if res, _ := do(t, "POST", ts.URL+"/api/update/install", "", map[string]string{"X-Eqlytics-Update": "1", "Origin": "https://evil.example"}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("install from foreign origin: %d, want 403", res.StatusCode)
	}
	// A test binary is a dev build with no archive to install.
	res, m = do(t, "POST", ts.URL+"/api/update/install", "", map[string]string{"X-Eqlytics-Update": "1"})
	if res.StatusCode != http.StatusInternalServerError || m["error"] == nil || s.RestartRequested() {
		t.Fatalf("install: %d %v restart=%v", res.StatusCode, m, s.RestartRequested())
	}
}

func TestReparseDeletesOnlyThatLogsData(t *testing.T) {
	s, ts, dir := newTestServer(t)
	data := filepath.Join(dir, "data")
	logA := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	logB := filepath.Join(dir, "eqlog_Ann_xegony.txt")
	os.WriteFile(logA, []byte("[Tue Aug 15 21:00:00 2023] You slash a rat for 10 points of damage.\n"), 0o644)
	os.WriteFile(logB, []byte("[Tue Aug 15 22:00:00 2023] You slash a cat for 7 points of damage.\n"), 0o644)
	for _, p := range []string{logA, logB} {
		if _, err := ingest.Run(t.Context(), ingest.Options{Path: p, Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	parts := func(root string) []string {
		var out []string
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".parquet") {
				out = append(out, p)
			}
			return nil
		})
		return out
	}
	idA, _ := source.LogID(logA)
	idB, _ := source.LogID(logB)
	var aFiles, bFiles []string
	for _, p := range parts(data) {
		switch {
		case strings.Contains(filepath.Base(p), idA):
			aFiles = append(aFiles, p)
		case strings.Contains(filepath.Base(p), idB):
			bFiles = append(bFiles, p)
		}
	}
	if len(aFiles) == 0 || len(bFiles) == 0 {
		t.Fatalf("parts A %v B %v", aFiles, bFiles)
	}
	// A stray old part of A that a resumed run would never touch.
	stray := filepath.Join(filepath.Dir(aFiles[0]), "..", "date=2020-01-01", "part-"+idA+"-777-777.parquet")
	os.MkdirAll(filepath.Dir(stray), 0o755)
	b, _ := os.ReadFile(aFiles[0])
	os.WriteFile(stray, b, 0o644)

	s.mu.Lock()
	s.cfg.LogPath, s.cfg.DataDir = logA, data
	s.mu.Unlock()
	// Follow A first: reparse must stop that tail and restart it.
	if res, m := do(t, "POST", ts.URL+"/api/tail/start", "", nil); res.StatusCode != 200 {
		t.Fatalf("start %v %v", res.Status, m)
	}
	if res, _ := do(t, "POST", ts.URL+"/api/tail/reparse", "", nil); res.StatusCode != 403 {
		t.Fatalf("reparse without header: %v", res.Status)
	}
	res, m := do(t, "POST", ts.URL+"/api/tail/reparse", "", map[string]string{"X-Eqlytics-Reparse": "1"})
	if res.StatusCode != 200 || m["reparse"] != true {
		t.Fatalf("reparse %v %v", res.Status, m)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !s.tailer.Status().CaughtUp && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	s.tailer.Stop()
	if st := s.tailer.Status(); st.Error != "" || !st.CaughtUp {
		t.Fatalf("status %+v", st)
	}
	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Errorf("stray part of A survived the reparse: %v", err)
	}
	for _, p := range bFiles {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("B's data was touched: %v", err)
		}
	}
	if pos, ok, _ := parquetstore.Resume(data, idA); !ok || pos.LineNo != 1 {
		t.Errorf("A's manifest after reparse: %v %v", pos, ok)
	}
	// Without a data folder there is nothing to reparse.
	s.mu.Lock()
	s.cfg.DataDir = ""
	s.mu.Unlock()
	if res, _ := do(t, "POST", ts.URL+"/api/tail/reparse", "", map[string]string{"X-Eqlytics-Reparse": "1"}); res.StatusCode != 400 {
		t.Errorf("reparse without data folder: %v", res.Status)
	}
}
