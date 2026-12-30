package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/server"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

const triggersUsage = `usage:
  eqlytics triggers list [-character Name_server]
  eqlytics triggers test [-pack FILE | -on] [-quiet] LOG   what would have fired, archives included
  eqlytics triggers watch LOG                      print what fires while you play
  eqlytics triggers import [-into FOLDER] FILE     a .eqtriggers pack or a GINA .gtp file
  eqlytics triggers export NAME FILE.eqtriggers    a folder or trigger; "" for everything
  eqlytics triggers on|off -character Name_server NAME

NAME is a folder or trigger: its name, a path such as Raids/Velious, or its id.
Every command takes -config FILE when you use another settings file; the
triggers lie next to it.`

// triggersCmd implements "eqlytics triggers".
func triggersCmd(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New(triggersUsage)
	}
	fs := flag.NewFlagSet("triggers "+args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	config := fs.String("config", server.DefaultConfigPath(), "settings file")
	var character, pack, into *string
	var on, quiet *bool
	want := 1 // arguments after the flags
	switch args[0] {
	case "list":
		character, want = fs.String("character", "", "show this character's switches, e.g. Anamorf_aradune"), 0
	case "test":
		pack = fs.String("pack", "", "test this .eqtriggers, .gtp or triggers.json file instead of your own triggers")
		on = fs.Bool("on", false, "only your triggers that are on for the log's character")
		quiet = fs.Bool("quiet", false, "only the summary")
	case "watch":
	case "import":
		into = fs.String("into", "", "put it into this folder")
	case "export":
		want = 2
	case "on", "off":
		character = fs.String("character", "", "the character, e.g. Anamorf_aradune")
	default:
		return errors.New(triggersUsage)
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != want {
		return errors.New(triggersUsage)
	}
	store, err := trigger.OpenStore(filepath.Dir(*config))
	if err != nil {
		return err
	}
	lib, sw := store.Get()
	key := ""
	if character != nil && *character != "" {
		name, srv, ok := strings.Cut(*character, "_")
		if !ok {
			return errors.New("give the character as Name_server, e.g. Anamorf_aradune")
		}
		key = trigger.CharacterKey(name, srv)
	}
	switch args[0] {
	case "list":
		list(lib, sw, key, stdout)
		return nil
	case "watch":
		return watch(store, fs.Arg(0), stdout)
	case "import":
		p, err := trigger.ReadPack(fs.Arg(0))
		if err != nil {
			return err
		}
		id, err := findTrigger(lib, *into)
		if err != nil {
			return err
		}
		res, err := store.Import(p, id)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s: %d triggers added, %d updated. A new folder is off for every character; turn it on with\n  eqlytics triggers on -character Name_server %q\n", p.Folder.Name, res.Added, res.Updated, p.Folder.Name)
		for _, n := range res.Notes {
			fmt.Fprintln(stdout, "note:", n)
		}
		return nil
	case "export":
		id, err := findTrigger(lib, fs.Arg(0))
		if err != nil {
			return err
		}
		p, err := store.Export(id)
		if err != nil {
			return err
		}
		return p.Write(fs.Arg(1))
	case "on", "off":
		if key == "" {
			return errors.New("-character is missing, e.g. -character Anamorf_aradune")
		}
		id, err := findTrigger(lib, fs.Arg(0))
		if err != nil || id == "" {
			return errors.Join(err, errors.New("name a folder or trigger"))
		}
		return store.Update(func(_ *trigger.Library, sw *trigger.Switches) error {
			sw.Set(key, id, args[0] == "on")
			return nil
		})
	}

	// test
	log := fs.Arg(0)
	name, srv, _ := source.CharacterServer(log)
	if *pack != "" {
		if strings.EqualFold(filepath.Ext(*pack), ".json") {
			// A library anywhere: read it as a store of its own.
			if filepath.Base(*pack) != "triggers.json" {
				return errors.New("name the library file triggers.json")
			}
			other, err := trigger.OpenStore(filepath.Dir(*pack))
			if err != nil {
				return err
			}
			lib, _ = other.Get()
		} else {
			p, err := trigger.ReadPack(*pack)
			if err != nil {
				return err
			}
			for _, n := range p.Notes {
				fmt.Fprintln(stdout, "note:", n)
			}
			lib = &trigger.Library{Root: *p.Folder}
		}
	}
	var triggers []*trigger.Trigger
	if *on {
		triggers = lib.Active(sw, trigger.CharacterKey(name, srv))
	} else {
		lib.Root.Walk(func(_ []*trigger.Folder, _ *trigger.Folder, t *trigger.Trigger) {
			if t != nil {
				triggers = append(triggers, t)
			}
		})
	}
	return testTriggers(triggers, log, *quiet, stdout)
}

func list(lib *trigger.Library, sw *trigger.Switches, key string, w io.Writer) {
	lib.Root.Walk(func(above []*trigger.Folder, f *trigger.Folder, t *trigger.Trigger) {
		if f == &lib.Root {
			return
		}
		id, name, on := "", "", false
		if f != nil {
			id, name, on = f.ID, f.Name+"/", f.On
		} else {
			id, name, on = t.ID, t.Name, t.On
		}
		mark := "off"
		if sw.On(key, id, on) {
			mark = "on"
		}
		fmt.Fprintf(w, "%-3s %s  %s%s\n", mark, id, strings.Repeat("  ", len(above)-1), name)
	})
}

// findTrigger returns the id of the folder or trigger with that id, name or
// path. "" is the top level.
func findTrigger(lib *trigger.Library, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	if _, f, t := lib.Find(name); f != nil || t != nil {
		return name, nil
	}
	var ids []string
	lib.Root.Walk(func(above []*trigger.Folder, f *trigger.Folder, t *trigger.Trigger) {
		if f == &lib.Root {
			return
		}
		id, last := "", ""
		if f != nil {
			id, last = f.ID, f.Name
		} else {
			id, last = t.ID, t.Name
		}
		path := ""
		for _, a := range above[1:] {
			path += a.Name + "/"
		}
		if strings.EqualFold(name, last) || strings.EqualFold(strings.Trim(name, "/"), path+last) {
			ids = append(ids, id)
		}
	})
	switch len(ids) {
	case 0:
		return "", fmt.Errorf("there is no folder or trigger %q", name)
	case 1:
		return ids[0], nil
	}
	return "", fmt.Errorf("%d folders and triggers are called %q; use the id from \"eqlytics triggers list\"", len(ids), name)
}

func describe(ev trigger.Event) string {
	switch {
	case ev.Splash != nil:
		return "splash  " + ev.Splash.Text
	case ev.Sound != nil:
		return "sound   " + ev.Sound.Name + ev.Sound.File
	case ev.Speech != nil:
		return "speech  " + ev.Speech.Text
	case ev.Timer != nil && ev.Timer.End.IsZero():
		return "timer   " + ev.Timer.Name + " counts up"
	case ev.Timer != nil:
		return fmt.Sprintf("timer   %s for %v", ev.Timer.Name, ev.Timer.End.Sub(ev.Timer.Start))
	case ev.Stopped != nil:
		return "ended   " + ev.Stopped.Name
	}
	return ""
}

// testTriggers runs a log and its archives through the triggers, with the
// log's own clock.
func testTriggers(triggers []*trigger.Trigger, log string, quiet bool, w io.Writer) error {
	fired := map[string]int{}
	e := trigger.NewEngine(func(ev trigger.Event) {
		if !quiet {
			fmt.Fprintf(w, "%s  %-24s %s\n", ev.At.Format(time.DateTime), ev.TriggerName, describe(ev))
		}
		fired[ev.Trigger]++
	})
	name, _, _ := source.CharacterServer(log)
	if err := e.Load(triggers, name); err != nil {
		fmt.Fprintln(w, "warning:", err)
	}
	var files []string
	archives, err := source.Archives(log)
	if err != nil {
		return err
	}
	for _, a := range archives {
		files = append(files, a.Path)
	}
	if _, err := os.Stat(log); err == nil || len(files) == 0 {
		files = append(files, log)
	}
	lines, spent := 0, time.Duration(0)
	var last time.Time
	for _, f := range files {
		in := make(chan []source.Line, 4)
		read := make(chan error, 1)
		go func() {
			read <- source.Read(context.Background(), f, source.Position{}, source.Options{}, in)
			close(in)
		}()
		for batch := range in {
			start := time.Now()
			for _, l := range batch {
				at, body, err := logline.Split(l.Text)
				if err != nil {
					continue
				}
				if at.Before(last) {
					at = last // the clock was set back
				}
				last = at
				e.Tick(at)
				e.Line(body, at)
				lines++
			}
			spent += time.Since(start)
		}
		if err := <-read; err != nil {
			return err
		}
	}
	matched := 0
	for _, t := range triggers {
		if fired[t.ID] > 0 {
			matched++
		}
	}
	perLine := time.Duration(0)
	if lines > 0 {
		perLine = spent / time.Duration(lines)
	}
	fmt.Fprintf(w, "%d of %d triggers fired on %d lines in %d files; %v per line\n", matched, len(triggers), lines, len(files), perLine)
	_, problems := e.State()
	for _, p := range problems {
		fmt.Fprintf(w, "stopped: %s: %s\n", p.Name, p.Reason)
	}
	return nil
}

// watch prints what fires in a log from now on.
func watch(store *trigger.Store, log string, w io.Writer) error {
	name, srv, _ := source.CharacterServer(log)
	pos, err := source.EndPosition(log)
	if err != nil {
		return err
	}
	e := trigger.NewEngine(func(ev trigger.Event) {
		fmt.Fprintf(w, "%s  %-24s %s\n", ev.At.Format(time.TimeOnly), ev.TriggerName, describe(ev))
	})
	key := trigger.CharacterKey(name, srv)
	if err := e.Load(store.Active(key), name); err != nil {
		fmt.Fprintln(w, "warning:", err)
	}
	n, _ := e.State()
	fmt.Fprintf(w, "%d triggers are on for %s. Press Ctrl-C to stop.\n", n, key)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := e.Run(ctx, log, pos); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}
