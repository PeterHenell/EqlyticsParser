package trigger

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func tr(id string) *Trigger {
	return &Trigger{ID: id, Name: "trigger " + id, Pattern: Pattern{Match: "x"}}
}

func dir(id string, on bool, folders []*Folder, ts ...*Trigger) *Folder {
	return &Folder{ID: id, Name: "folder " + id, On: on, Folders: folders, Triggers: ts}
}

func openStore(t *testing.T, root Folder) *Store {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "eqlytics"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(l *Library, _ *Switches) error { l.Root = root; return nil }); err != nil {
		t.Fatal(err)
	}
	return s
}

func activeIDs(s *Store, character string) string {
	var out []string
	for _, t := range s.Active(character) {
		out = append(out, t.ID)
	}
	return strings.Join(out, " ")
}

func TestSwitchesAndFolders(t *testing.T) {
	s := openStore(t, Folder{Folders: []*Folder{dir("velious", true, []*Folder{dir("kael", true, nil, tr("a"), tr("b"))}, tr("c"))}, Triggers: []*Trigger{tr("d")}})
	const bob, ann = "Bob_xegony", "Ann_xegony"
	set := func(who, id string, on bool) {
		t.Helper()
		if err := s.Update(func(_ *Library, sw *Switches) error { sw.Set(who, id, on); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	want := func(who, ids string) {
		t.Helper()
		if got := activeIDs(s, who); got != ids {
			t.Errorf("%s runs %q, want %q", who, got, ids)
		}
	}
	want(bob, "")
	set(bob, "a", true)
	set(bob, "c", true)
	want(bob, "c a")
	want(ann, "")
	set(bob, "velious", false)
	want(bob, "")
	set(bob, "velious", true) // the switches inside are as they were
	want(bob, "c a")
	if err := s.Update(func(_ *Library, sw *Switches) error { sw.Copy(bob, ann); return nil }); err != nil {
		t.Fatal(err)
	}
	set(ann, "a", false)
	want(ann, "c")
	want(bob, "c a")

	move := func(into string, ids ...string) error {
		return s.Update(func(l *Library, _ *Switches) error { return l.Move(ids, into) })
	}
	if move("kael", "velious") == nil || move("velious", "velious") == nil || move("nowhere", "a") == nil || move("", "a", "nope") == nil {
		t.Error("an impossible move worked")
	}
	set(bob, "kael", false)
	want(bob, "c")
	if err := move("", "a", "kael"); err != nil { // out of the folder that is off
		t.Fatal(err)
	}
	want(bob, "a c")

	// A second program sees the same, and removing forgets the switches.
	again, err := OpenStore(s.Dir)
	if err != nil || activeIDs(again, bob) != "a c" {
		t.Errorf("read back %q, %v", activeIDs(again, bob), err)
	}
	s.Update(func(l *Library, _ *Switches) error { l.Remove("velious"); return nil })
	want(bob, "a")
	if _, sw := s.Get(); len(sw.Characters[bob]) != 2 { // a, kael
		t.Errorf("switches %v", sw.Characters[bob])
	}
}

func TestStoreHandEdits(t *testing.T) {
	s := openStore(t, Folder{Triggers: []*Trigger{tr("a")}})
	path := filepath.Join(s.Dir, libraryFile)
	good, _ := os.ReadFile(path)
	if ch, err := s.Changed(); ch || err != nil {
		t.Errorf("changed without a change: %v, %v", ch, err)
	}
	os.WriteFile(path, []byte("{broken"), 0o644)
	if ch, err := s.Changed(); ch || err == nil {
		t.Errorf("broken file: %v, %v", ch, err)
	}
	if ch, err := s.Changed(); ch || err != nil {
		t.Errorf("the same error is reported again: %v, %v", ch, err)
	}
	if l, _ := s.Get(); len(l.Root.Triggers) != 1 {
		t.Error("a broken file lost the library in memory")
	}
	os.WriteFile(path, []byte(strings.Replace(string(good), "trigger a", "by hand", 1)), 0o644)
	os.Chtimes(path, time.Now(), time.Now().Add(time.Minute))
	if s.Update(func(*Library, *Switches) error { return nil }) == nil {
		t.Error("an update overwrote a change made by hand")
	}
	if ch, err := s.Changed(); !ch || err != nil {
		t.Errorf("repaired file: %v, %v", ch, err)
	}
	if l, _ := s.Get(); l.Root.Triggers[0].Name != "by hand" {
		t.Error("the change was not read")
	}
}

func TestValidate(t *testing.T) {
	bad := map[string]func(*Trigger){
		"expression": func(t *Trigger) { t.Match = "(" },
		"empty":      func(t *Trigger) { t.Match = "" },
		"id":         func(t *Trigger) { t.ID = "../x" },
		"color":      func(t *Trigger) { t.Splash = &Splash{Color: "red;"} },
		"sound":      func(t *Trigger) { t.Sound = &Sound{Name: "moo"} },
		"path":       func(t *Trigger) { t.Sound = &Sound{File: "../../x.wav"} },
		"program":    func(t *Trigger) { t.Sound = &Sound{File: "x.exe"} },
		"timer":      func(t *Trigger) { t.Timer = &Timer{Kind: Countdown, Again: Restart} },
		"again":      func(t *Trigger) { t.Timer = &Timer{Kind: Stopwatch} },
		"end early": func(t *Trigger) {
			t.Timer = &Timer{Kind: Stopwatch, Again: Restart, EndEarly: []Pattern{{Match: "["}}}
		},
	}
	for name, spoil := range bad {
		x := tr("a")
		spoil(x)
		if (&Library{Root: Folder{Triggers: []*Trigger{x}}}).Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if (&Library{Root: Folder{Triggers: []*Trigger{tr("a"), tr("a")}}}).Validate() == nil {
		t.Error("a double id was accepted")
	}
	if (&Library{Format: Format + 1}).Validate() == nil {
		t.Error("a newer format was accepted")
	}
}

func TestPackRoundTrip(t *testing.T) {
	a := tr("a")
	a.Sound = &Sound{File: "raid.wav", Volume: 50}
	b := tr("b")
	b.Timer = &Timer{Kind: Countdown, Seconds: 9, Again: Restart, End: &Actions{Sound: &Sound{File: "raid.wav"}}}
	from := openStore(t, Folder{Folders: []*Folder{dir("velious", true, []*Folder{dir("kael", true, nil, a)}, b)}})
	writeFile(from.SoundPath("raid.wav"), []byte("author's sound"))
	export := func() string {
		t.Helper()
		p, err := from.Export("velious")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "velious"+PackExt)
		if err := p.Write(path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	to := openStore(t, Folder{Folders: []*Folder{dir("mine", true, nil)}})
	writeFile(to.SoundPath("raid.wav"), []byte("my own sound"))
	load := func(path, into string) ImportResult {
		t.Helper()
		p, err := ReadPack(path)
		if err != nil {
			t.Fatal(err)
		}
		r, err := to.Import(p, into)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := load(export(), "mine"); r.Added != 2 || r.Updated != 0 || r.Folder != "velious" {
		t.Errorf("first import %+v", r)
	}
	if got := activeIDs(to, "Bob_x"); got != "" {
		t.Errorf("a new pack runs %q", got)
	}
	to.Update(func(_ *Library, sw *Switches) error { sw.Set("Bob_x", "velious", true); return nil })
	if got := activeIDs(to, "Bob_x"); got != "b a" {
		t.Errorf("switched on it runs %q", got)
	}
	l, _ := to.Get()
	_, _, got := l.Find("a")
	if b, _ := os.ReadFile(to.SoundPath(got.Sound.File)); string(b) != "author's sound" || got.Sound.File == "raid.wav" || got.Sound.Volume != 50 {
		t.Errorf("sound %+v holds %q", got.Sound, b)
	}
	if b, _ := os.ReadFile(to.SoundPath("raid.wav")); string(b) != "my own sound" {
		t.Error("the import replaced the player's own sound")
	}

	// A newer version finds what was moved and keeps the switches.
	to.Update(func(l *Library, sw *Switches) error { sw.Set("Bob_x", "b", false); return l.Move([]string{"a"}, "") })
	from.Update(func(l *Library, _ *Switches) error {
		_, _, x := l.Find("a")
		x.Name = "better"
		_, f, _ := l.Find("kael")
		f.Triggers = append(f.Triggers, tr("new"))
		return nil
	})
	if r := load(export(), ""); r.Added != 1 || r.Updated != 2 {
		t.Errorf("second import %+v", r)
	}
	l, _ = to.Get()
	parent, _, x := l.Find("a")
	if parent != &l.Root || x.Name != "better" || activeIDs(to, "Bob_x") != "a new" {
		t.Errorf("after the update: %q in %q, runs %q", x.Name, parent.Name, activeIDs(to, "Bob_x"))
	}
	if e, _ := os.ReadDir(filepath.Join(to.Dir, soundsDir)); len(e) != 2 {
		t.Errorf("%d sound files", len(e))
	}

	// One trigger alone, and everything.
	for _, id := range []string{"a", ""} {
		p, err := from.Export(id)
		if err != nil || p.Folder == nil || len(p.Sounds) != 1 {
			t.Errorf("export %q: %+v, %v", id, p, err)
		}
	}
}

func TestReadPackRejects(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no pack":    {"x.txt": "hi"},
		"damaged":    {packFile: "{"},
		"empty":      {packFile: `{"format":1}`},
		"newer":      {packFile: `{"format":99,"folder":{"id":"a","name":"a"}}`},
		"null":       {packFile: `{"format":1,"folder":{"id":"a","name":"a","triggers":[null]}}`},
		"path":       {packFile: `{"format":1,"folder":{"id":"a","name":"a","triggers":[{"id":"b","name":"b","match":"x","sound":{"file":"../evil.wav"}}]}}`, "sounds/../evil.wav": "x"},
		"lost sound": {packFile: `{"format":1,"folder":{"id":"a","name":"a","triggers":[{"id":"b","name":"b","match":"x","sound":{"file":"x.wav"}}]}}`},
	} {
		if p, err := ReadPack(zipFile(t, files)); err == nil {
			t.Errorf("%s: read as %+v", name, p)
		}
	}
	plain := filepath.Join(t.TempDir(), "x.eqtriggers")
	os.WriteFile(plain, []byte("not a zip"), 0o644)
	if _, err := ReadPack(plain); err == nil {
		t.Error("a text file was read")
	}
}

func zipFile(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pack.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

const ginaXML = "\ufeff" + `<?xml version="1.0" encoding="utf-8"?>
<SharedData><TriggerGroups><TriggerGroup><Name>Raids</Name><Comments>by me</Comments>
 <Triggers>
  <Trigger><Name>Rampage</Name><TriggerText>{S} goes on a rampage against {C}</TriggerText><EnableRegex>True</EnableRegex>
   <UseText>True</UseText><DisplayText>RAMP {S}</DisplayText><UseTextToVoice>True</UseTextToVoice><InterruptSpeech>True</InterruptSpeech><TextToVoiceText>rampage</TextToVoiceText>
   <PlayMediaFile>True</PlayMediaFile><MediaFileName>C:\Sounds\ding.wav</MediaFileName><CopyToClipboard>True</CopyToClipboard><TimerType>NoTimer</TimerType></Trigger>
  <Trigger><Name>Rampage</Name><TriggerText>(plain) text</TriggerText><EnableRegex>False</EnableRegex><UseText>True</UseText><DisplayText>p</DisplayText></Trigger>
  <Trigger><Name>Broken</Name><TriggerText>(</TriggerText><EnableRegex>True</EnableRegex></Trigger>
 </Triggers>
 <TriggerGroups><TriggerGroup><Name>Timers</Name><Triggers>
  <Trigger><Name>Slain</Name><TriggerText>^(You have slain (.+)|(.+) has been slain by .+)!$</TriggerText><EnableRegex>True</EnableRegex>
   <TimerType>Timer</TimerType><TimerName>${2}${3}</TimerName><RestartBasedOnTimerName>False</RestartBasedOnTimerName>
   <TimerMillisecondDuration></TimerMillisecondDuration><TimerDuration>300</TimerDuration><TimerStartBehavior>StartNewTimer</TimerStartBehavior>
   <TimerEndingTime>30</TimerEndingTime><UseTimerEnding>True</UseTimerEnding><UseTimerEnded>True</UseTimerEnded>
   <TimerEndingTrigger><UseText>True</UseText><DisplayText>spawn soon</DisplayText></TimerEndingTrigger>
   <TimerEndedTrigger><UseText>True</UseText><DisplayText>spawn</DisplayText></TimerEndedTrigger>
   <TimerEarlyEnders /><TimerEarlyEnders><EarlyEnder><EarlyEndText>^You have entered (?!.*Arena)</EarlyEndText><EnableRegex>True</EnableRegex></EarlyEnder></TimerEarlyEnders></Trigger>
  <Trigger><Name>Rep</Name><TriggerText>rep</TriggerText><EnableRegex>True</EnableRegex><TimerType>RepeatingTimer</TimerType><TimerMillisecondDuration>1500</TimerMillisecondDuration><TimerDuration>2</TimerDuration><TimerStartBehavior>RestartTimer</TimerStartBehavior><RestartBasedOnTimerName>True</RestartBasedOnTimerName></Trigger>
 </Triggers></TriggerGroup></TriggerGroups>
</TriggerGroup></TriggerGroups></SharedData>`

func TestImportGINA(t *testing.T) {
	p, err := ReadPack(zipFile(t, map[string]string{"ShareData.xml": ginaXML}))
	if err != nil {
		t.Fatal(err)
	}
	f := p.Folder
	if f.Name != "Raids" || f.Comment != "by me" || len(f.Triggers) != 2 || len(f.Folders) != 1 || len(f.Folders[0].Triggers) != 2 {
		t.Fatalf("folder %+v", f)
	}
	r := f.Triggers[0]
	if r.Splash.Text != "RAMP {S}" || !r.Speech.Interrupt || r.Speech.Text != "rampage" || r.Sound.Name != "chime" || r.Timer != nil {
		t.Errorf("rampage %+v %+v", r, r.Actions)
	}
	if !f.Triggers[1].Plain || f.Triggers[1].ID == r.ID {
		t.Errorf("plain %+v", f.Triggers[1])
	}
	slain, rep := f.Folders[0].Triggers[0].Timer, f.Folders[0].Triggers[1].Timer
	if slain.Kind != Countdown || slain.Seconds != 300 || slain.Again != Another || slain.WarnAt != 30 || slain.Warn.Splash.Text != "spawn soon" ||
		slain.End.Splash.Text != "spawn" || len(slain.EndEarly) != 1 {
		t.Errorf("slain %+v", slain)
	}
	if rep.Kind != Repeat || rep.Seconds != 1.5 || rep.Again != Restart {
		t.Errorf("repeating %+v", rep)
	}
	for _, want := range []string{"ding.wav", "clipboard", "Broken: left out"} {
		if !slices.ContainsFunc(p.Notes, func(n string) bool { return strings.Contains(n, want) }) {
			t.Errorf("no note about %s in %q", want, p.Notes)
		}
	}

	s := openStore(t, Folder{})
	for i, want := range []ImportResult{{Added: 4}, {Updated: 4}} {
		if got, err := s.Import(p, ""); err != nil || got.Added != want.Added || got.Updated != want.Updated {
			t.Errorf("import %d: %+v, %v", i+1, got, err)
		}
	}
	play := newScript(t, f.Folders[0].Triggers[0])
	play.at(0, "A fire giant has been slain by Bob!")
	play.at(400)
	play.want("0 start A fire giant", "270 splash spawn soon", "300 splash spawn", "300 stop A fire giant")
}
