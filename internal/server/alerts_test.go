package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAlertSettings(t *testing.T) {
	s, _, _ := newTestServer(t)
	a := s.triggers.alerts
	path := filepath.Join(filepath.Dir(s.ConfigPath), "overlays.json")
	call := func(method, url, body string) (int, AlertStatus) {
		t.Helper()
		r := httptest.NewRequest(method, "http://127.0.0.1:7070"+url, strings.NewReader(body))
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		var st AlertStatus
		json.Unmarshal(w.Body.Bytes(), &st)
		return w.Code, st
	}

	code, st := call("GET", "/api/overlays", "")
	if code != http.StatusOK || !st.Settings.Show || st.Settings.Volume != 70 || len(st.Sounds) != 6 {
		t.Fatalf("defaults: %d %+v", code, st)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("reading the settings wrote a file")
	}

	told := false
	s.OnMuted = func(on bool) { told = on }
	st.Settings.Mute, st.Settings.Splash.X = true, 0.1
	b, _ := json.Marshal(st.Settings)
	if code, st = call("PUT", "/api/overlays", string(b)); code != http.StatusOK || !st.Settings.Mute || !told || !s.Muted() {
		t.Errorf("save: %d %+v, tray told %v", code, st, told)
	}
	st.Settings.Splash.X = 0.9 // sticks out
	b, _ = json.Marshal(st.Settings)
	if code, _ = call("PUT", "/api/overlays", string(b)); code != http.StatusBadRequest || a.settings().Splash.X != 0.1 {
		t.Errorf("an area outside the monitor: %d", code)
	}
	if err := s.SetMuted(false); err != nil || s.Muted() {
		t.Error("the tray cannot switch the sound on:", err)
	}

	// Edited by hand; what the file lacks keeps its default.
	os.WriteFile(path, []byte(`{"format": 1, "volume": 5}`), 0o644)
	os.Chtimes(path, time.Now(), time.Now().Add(time.Minute))
	if !a.reload() || a.settings().Volume != 5 || !a.settings().Show || a.settings().Timers.W == 0 {
		t.Errorf("after a change by hand: %+v", a.settings())
	}
	os.WriteFile(path, []byte(`{"format": 1, `), 0o644)
	if a.reload(); a.settings().Volume != 5 || a.status().Error == "" {
		t.Errorf("a broken file: %+v", a.status())
	}
	if code, _ = call("POST", "/api/overlays/test", `{"what": "nonsense"}`); code != http.StatusBadRequest {
		t.Errorf("unknown test: %d", code)
	}
	if code, _ = call("POST", "/api/overlays/test", `{"what": "overlays"}`); code != http.StatusOK {
		t.Errorf("sample overlays: %d", code)
	}
}
