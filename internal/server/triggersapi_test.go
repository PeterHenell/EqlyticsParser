package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

func TestTriggersAPI(t *testing.T) {
	s, _, dir := newTestServer(t)
	log := filepath.Join(dir, "eqlog_Bob_xegony.txt")
	os.WriteFile(log, []byte("[Sun Aug 20 19:43:26 2023] a goblin has been mesmerized.\n[Sun Aug 20 19:43:27 2023] Nothing here.\n[Sun Aug 20 19:43:28 2023] an orc has been mesmerized.\n"), 0o644)
	s.cfg.LogPath, s.cfg.LogDir = log, dir
	h := s.Handler()
	raw := func(path string, body []byte) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1:7070/api/triggers/"+path, bytes.NewReader(body)))
		return w
	}
	call := func(path string, body any) (out TriggerLibrary) {
		t.Helper()
		b, _ := json.Marshal(body)
		w := raw(path, b)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	type m = map[string]any

	lib := call("starter", m{"character": "Bob_xegony"})
	if lib.Imported == nil || lib.Imported.Added < 10 || !lib.Switches["Bob_xegony"][trigger.StarterID] {
		t.Errorf("starter set: %+v, %v", lib.Imported, lib.Switches)
	}
	if n := len(s.triggers.store.Active("Ann_xegony")); n != 0 {
		t.Errorf("%d starter triggers are on for Ann", n)
	}
	if w := raw("starter", []byte(`{}`)); w.Code != http.StatusBadRequest {
		t.Error("added the starter set twice")
	}
	call("delete", m{"id": trigger.StarterID})

	mezzed := m{"name": "Mez", "match": `^(?<mob>.+) has been mesmerized`, "splash": m{"text": "${mob}!"},
		"timer": m{"kind": "countdown", "seconds": 30, "again": "restart", "name": "Mez ${mob}"}}
	folder := call("folder", m{"name": " Mez spells "}).Saved
	lib = call("save", m{"parent": folder, "character": "Bob_xegony", "trigger": mezzed})
	id := lib.Saved
	if f := lib.Root.Folders[0]; f.Name != "Mez spells" || !f.On || f.Triggers[0].ID != id || f.Triggers[0].On {
		t.Fatalf("after saving: %+v", f)
	}
	if !lib.Switches["Bob_xegony"][id] || len(lib.Characters) == 0 || lib.Characters[0] != "Bob_xegony" {
		t.Errorf("switches %v, characters %v", lib.Switches, lib.Characters)
	}
	if n := len(s.triggers.store.Active("Bob_xegony")); n != 1 {
		t.Errorf("%d triggers are on for Bob", n)
	}
	if n := len(s.triggers.store.Active("Ann_xegony")); n != 0 {
		t.Errorf("%d triggers are on for Ann", n)
	}

	mezzed["id"], mezzed["name"] = id, "Mesmerized"
	lib = call("save", m{"trigger": mezzed})
	if f := lib.Root.Folders[0]; len(f.Triggers) != 1 || f.Triggers[0].Name != "Mesmerized" {
		t.Errorf("after editing: %+v", f)
	}
	other := call("folder", m{"name": "Other", "parent": folder}).Saved
	if w := raw("move", []byte(`{"ids":["`+folder+`"],"into":"`+other+`"}`)); w.Code != http.StatusBadRequest {
		t.Error("moved a folder into itself")
	}
	if lib = call("move", m{"ids": []string{id}, "into": other}); lib.Root.Folders[0].Folders[0].Triggers[0].ID != id {
		t.Error("the trigger did not move")
	}
	call("switch", m{"character": "Bob_xegony", "id": other, "on": false})
	if n := len(s.triggers.store.Active("Bob_xegony")); n != 0 {
		t.Error("a trigger runs in a folder that is off")
	}
	if lib = call("copy-switches", m{"from": "Bob_xegony", "to": "Ann_xegony"}); !lib.Switches["Ann_xegony"][id] {
		t.Error("the switches were not copied")
	}

	var line struct {
		Matches  bool
		Captured []trigger.Capture
		Events   []trigger.Event
	}
	b, _ := json.Marshal(m{"trigger": mezzed, "line": "[Sun Aug 20 19:43:26 2023] a goblin has been mesmerized.", "character": "Bob_xegony"})
	json.Unmarshal(raw("line", b).Body.Bytes(), &line)
	if !line.Matches || len(line.Events) != 2 || line.Events[0].Splash.Text != "a goblin!" || line.Events[1].Timer.Name != "Mez a goblin" {
		t.Errorf("one line: %+v", line)
	}
	b, _ = json.Marshal(m{"trigger": mezzed, "line": "Nothing."})
	line.Events = nil
	json.Unmarshal(raw("line", b).Body.Bytes(), &line)
	if line.Matches || line.Events[0].Splash.Text != "${mob}!" {
		t.Errorf("a line that does not match: %+v", line)
	}
	var test struct {
		Total, Lines int
		Hits         []TriggerHit
	}
	b, _ = json.Marshal(m{"trigger": mezzed})
	json.Unmarshal(raw("test", b).Body.Bytes(), &test)
	if test.Total != 2 || test.Lines != 3 || test.Hits[0].Line != "an orc has been mesmerized." {
		t.Errorf("test on the log: %+v", test)
	}
	if w := raw("test?log="+url.QueryEscape(s.ConfigPath), b); w.Code != http.StatusBadRequest {
		t.Error("read a file that is no log")
	}

	// Export, delete, import again.
	if runtime.GOOS == "linux" {
		t.Setenv("HOME", dir)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "conf"))
		os.MkdirAll(filepath.Join(dir, "conf"), 0o755)
		os.WriteFile(filepath.Join(dir, "conf", "user-dirs.dirs"), []byte("XDG_DOWNLOAD_DIR=\"$HOME/Hämtningar\"\n"), 0o644)
		var paths [2]string
		for i := range paths {
			var out struct{ Path string }
			json.Unmarshal(raw("export", []byte(`{"id":"`+folder+`"}`)).Body.Bytes(), &out)
			paths[i] = out.Path
		}
		if paths[0] != filepath.Join(dir, "Hämtningar", "Mez spells.eqtriggers") || !strings.HasSuffix(paths[1], "Mez spells (2).eqtriggers") {
			t.Fatalf("exported to %q", paths)
		}
		if lib = call("delete", m{"id": folder}); len(lib.Root.Folders) != 0 || len(lib.Switches["Bob_xegony"]) != 0 {
			t.Errorf("after deleting: %+v", lib)
		}
		pack, _ := os.ReadFile(paths[0])
		w := raw("import?name="+url.QueryEscape(`C:\x\Mez spells.eqtriggers`), pack)
		lib = TriggerLibrary{}
		json.Unmarshal(w.Body.Bytes(), &lib)
		if lib.Imported == nil || lib.Imported.Added != 1 || lib.Root.Folders[0].On {
			t.Errorf("import: %s", w.Body)
		}
	}
	if w := raw("import?name=x.gtp", []byte("not a zip")); w.Code != http.StatusBadRequest {
		t.Error("imported nonsense")
	}

	beep, _ := os.ReadFile("../sound/testdata/beep.ogg")
	w := raw("sound?name="+url.QueryEscape("../../my beep.ogg"), beep)
	lib = TriggerLibrary{}
	json.Unmarshal(w.Body.Bytes(), &lib)
	if len(lib.Files) != 1 || lib.Files[0] != "my beep.ogg" && lib.Files[0] != lib.Saved || strings.ContainsAny(lib.Saved, `/\`) {
		t.Errorf("sound: %d %+v %q", w.Code, lib.Files, lib.Saved)
	}
	if w := raw("sound?name=x.wav", []byte("RIFFnonsense")); w.Code != http.StatusBadRequest {
		t.Error("took a damaged sound")
	}

	// A file broken by hand is not overwritten.
	path := filepath.Join(s.triggers.store.Dir, "triggers.json")
	os.WriteFile(path, []byte("{oops"), 0o644)
	if w := raw("folder", []byte(`{"name":"x"}`)); w.Code != http.StatusBadRequest {
		t.Error("saved over a broken file")
	}
	if b, _ := os.ReadFile(path); string(b) != "{oops" {
		t.Error("the broken file was replaced")
	}
}
