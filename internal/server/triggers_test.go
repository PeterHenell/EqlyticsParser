package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

func TestLogWatch(t *testing.T) {
	dir := t.TempDir()
	bob, ann := filepath.Join(dir, "eqlog_Bob_xegony.txt"), filepath.Join(dir, "eqlog_Ann_xegony.txt")
	add := func(path string) {
		f, _ := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		f.WriteString("0123456789")
		f.Close()
	}
	add(bob)
	add(ann)
	var w logWatch
	t0 := time.Now()
	check := func(sec int, want string, from int64) {
		t.Helper()
		if next, pos := w.check(bob, t0.Add(time.Duration(sec)*time.Second)); next != want || pos != from {
			t.Errorf("after %d s: %q from %d, want %q from %d", sec, filepath.Base(next), pos, filepath.Base(want), from)
		}
	}
	check(0, "", 0)
	check(60, "", 0) // nothing grows
	add(bob)
	check(61, "", 0)
	add(ann)
	check(65, "", 0) // both games run
	add(ann)
	check(75, ann, 20)
	cid := filepath.Join(dir, "eqlog_Cid_xegony.txt") // a character's first log
	add(cid)
	check(80, cid, 0)
}

func TestTriggersFollowThePlayer(t *testing.T) {
	s, _, dir := newTestServer(t)
	write := func(who, body string) string {
		path := filepath.Join(dir, "eqlog_"+who+"_xegony.txt")
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		fmt.Fprintf(f, "[%s] %s\n", time.Now().Format(logline.Layout), body)
		return path
	}
	store := s.triggers.store
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(store.Update(func(l *trigger.Library, sw *trigger.Switches) error {
		l.Root.Triggers = []*trigger.Trigger{{ID: "ping", Name: "Ping", Pattern: trigger.Pattern{Match: `^{C} says ping (?<n>\w+)`},
			Actions: trigger.Actions{Splash: &trigger.Splash{Text: "${n}"}}}}
		sw.Set("Bob_xegony", "ping", true)
		return nil
	}))
	bob := write("Bob", "Bob says ping old")
	cfg := s.Config()
	cfg.LogPath, cfg.LogDir, cfg.AutoStart = bob, dir, true
	must(SaveConfig(s.ConfigPath, cfg))
	s.cfg = cfg
	ln, err := Listen("127.0.0.1:0")
	must(err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, ln) }()
	defer func() { cancel(); <-done }()

	status := func() (st TriggerStatus) {
		rec := httptest.NewRecorder()
		s.triggerStatus(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		json.Unmarshal(rec.Body.Bytes(), &st)
		return st
	}
	until := func(what string, ok func(TriggerStatus) bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if ok(status()) {
				return
			}
		}
		t.Fatalf("%s: %+v", what, status())
	}
	last := func(text string) func(TriggerStatus) bool {
		return func(st TriggerStatus) bool {
			return len(st.Recent) > 0 && st.Recent[len(st.Recent)-1].Splash.Text == text
		}
	}
	until("Bob's triggers run", func(st TriggerStatus) bool { return st.Character == "Bob_xegony" && st.Running == 1 })
	time.Sleep(100 * time.Millisecond) // the reader opens the log
	write("Bob", "Ann says ping wrong")
	write("Bob", "Bob says ping one")
	until("the line fires", last("one"))
	if n := len(status().Recent); n != 1 {
		t.Errorf("%d events; an old line or another name fired", n)
	}

	// A change in the files takes effect without a restart.
	other, err := trigger.OpenStore(store.Dir)
	must(err)
	must(other.Update(func(_ *trigger.Library, sw *trigger.Switches) error {
		sw.Set("Bob_xegony", "ping", false)
		sw.Set("Ann_xegony", "ping", true)
		return nil
	}))
	until("the switch is off", func(st TriggerStatus) bool { return st.Running == 0 })

	s.switchLog(bob, write("Ann", "Welcome to EverQuest!"))
	until("Ann's triggers run", func(st TriggerStatus) bool { return st.Character == "Ann_xegony" && st.Running == 1 })
	time.Sleep(100 * time.Millisecond)
	write("Ann", "Ann says ping two")
	until("Ann's line fires", last("two"))
	if c, _ := LoadConfig(s.ConfigPath); filepath.Base(c.LogPath) != "eqlog_Ann_xegony.txt" {
		t.Errorf("saved log %s", c.LogPath)
	}
}
