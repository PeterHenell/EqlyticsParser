package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/sound"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

// TriggerLibrary is GET /api/triggers: all the Triggers page needs.
type TriggerLibrary struct {
	Root *trigger.Folder `json:"root"`
	// Switches holds each character's choices by folder or trigger id.
	Switches map[string]map[string]bool `json:"switches"`
	// Characters can be picked: those with a log or with choices.
	Characters []string `json:"characters"`
	// Current is the character whose log is followed.
	Current string   `json:"current"`
	Sounds  []string `json:"sounds"` // built in
	Files   []string `json:"files"`  // the player's own
	Error   string   `json:"error,omitempty"`
	// Imported is set in the answer to an import.
	Imported *trigger.ImportResult `json:"imported,omitempty"`
	// Saved is the id of what was just saved.
	Saved string `json:"saved,omitempty"`
}

func (s *Server) triggerLibrary() TriggerLibrary {
	r := s.triggers
	lib, sw := r.store.Get()
	out := TriggerLibrary{Root: &lib.Root, Switches: sw.Characters, Sounds: trigger.Sounds, Files: r.store.SoundFiles()}
	if out.Switches == nil {
		out.Switches = map[string]map[string]bool{}
	}
	r.mu.Lock()
	out.Current, out.Error = r.character, r.err
	r.mu.Unlock()
	add := func(key string) {
		if key != "" && !slices.Contains(out.Characters, key) {
			out.Characters = append(out.Characters, key)
		}
	}
	add(out.Current)
	cfg := s.Config()
	paths := []string{cfg.LogPath}
	dir := cfg.LogDir
	if dir == "" && cfg.LogPath != "" {
		dir = filepath.Dir(cfg.LogPath)
	}
	if _, logs, err := FindLogs(dir); err == nil {
		for _, l := range logs {
			paths = append(paths, l.Path)
		}
	}
	for _, p := range paths {
		if name, srv, ok := source.CharacterServer(p); ok {
			add(trigger.CharacterKey(name, srv))
		}
	}
	for key := range sw.Characters {
		add(key)
	}
	slices.Sort(out.Characters)
	return out
}

// maxUpload is enough for the largest pack.
const maxUpload = 256 << 20

func decodeBody[T any](r *http.Request) (T, error) {
	var v T
	err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&v)
	return v, err
}

// triggerRoutes registers /api/triggers/*.
func (s *Server) triggerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/triggers/status", s.triggerStatus)
	mux.HandleFunc("GET /api/triggers", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, s.triggerLibrary()) })

	// change answers with the library after f changed it.
	change := func(path string, f func(r *http.Request, out *TriggerLibrary) error) {
		mux.HandleFunc("POST /api/triggers/"+path, func(w http.ResponseWriter, r *http.Request) {
			// Take in what was edited by hand, instead of refusing to save.
			if changed, err := s.triggers.store.Changed(); changed || err != nil {
				s.triggers.setErr(err)
			}
			var extra TriggerLibrary
			if err := f(r, &extra); err != nil {
				httpError(w, http.StatusBadRequest, err)
				return
			}
			select {
			case s.triggers.changed <- struct{}{}:
			default:
			}
			out := s.triggerLibrary()
			out.Imported, out.Saved = extra.Imported, extra.Saved
			writeJSON(w, out)
		})
	}
	update := func(f func(*trigger.Library, *trigger.Switches) error) error { return s.triggers.store.Update(f) }

	change("save", func(r *http.Request, out *TriggerLibrary) error {
		req, err := decodeBody[struct {
			Parent    string           `json:"parent"`
			Character string           `json:"character"` // a new trigger is on for this one
			Trigger   *trigger.Trigger `json:"trigger"`
		}](r)
		if err != nil || req.Trigger == nil {
			return errors.Join(errors.New("no trigger"), err)
		}
		t := req.Trigger
		return update(func(l *trigger.Library, sw *trigger.Switches) error {
			if t.ID != "" {
				_, _, old := l.Find(t.ID)
				if old == nil {
					return errors.New("the trigger is gone; it was deleted or its file was changed")
				}
				t.On = old.On
				*old = *t
				out.Saved = t.ID
				return nil
			}
			_, dst, _ := l.Find(req.Parent)
			if dst == nil {
				return errors.New("the folder is gone")
			}
			t.ID, t.On = trigger.NewID(), false
			dst.Triggers = append(dst.Triggers, t)
			if req.Character != "" {
				sw.Set(req.Character, t.ID, true)
			}
			out.Saved = t.ID
			return nil
		})
	})
	change("folder", func(r *http.Request, out *TriggerLibrary) error {
		req, err := decodeBody[struct {
			ID      string `json:"id"`
			Parent  string `json:"parent"`
			Name    string `json:"name"`
			Comment string `json:"comment"`
		}](r)
		if err != nil {
			return err
		}
		return update(func(l *trigger.Library, _ *trigger.Switches) error {
			id := req.ID
			if id == "" {
				id = trigger.NewID()
				_, dst, _ := l.Find(req.Parent)
				if dst == nil {
					return errors.New("the folder is gone")
				}
				// Its triggers decide; a folder is only switched off on purpose.
				dst.Folders = append(dst.Folders, &trigger.Folder{ID: id, On: true})
			}
			_, f, _ := l.Find(id)
			if f == nil {
				return errors.New("the folder is gone")
			}
			f.Name, f.Comment = strings.TrimSpace(req.Name), req.Comment
			out.Saved = id
			return nil
		})
	})
	change("move", func(r *http.Request, _ *TriggerLibrary) error {
		req, err := decodeBody[struct {
			IDs  []string `json:"ids"`
			Into string   `json:"into"`
		}](r)
		if err != nil {
			return err
		}
		return update(func(l *trigger.Library, _ *trigger.Switches) error { return l.Move(req.IDs, req.Into) })
	})
	change("delete", func(r *http.Request, _ *TriggerLibrary) error {
		req, err := decodeBody[struct {
			ID string `json:"id"`
		}](r)
		if err != nil {
			return err
		}
		return update(func(l *trigger.Library, _ *trigger.Switches) error {
			if req.ID == "" || !l.Remove(req.ID) {
				return errors.New("it is gone already")
			}
			return nil
		})
	})
	change("switch", func(r *http.Request, _ *TriggerLibrary) error {
		req, err := decodeBody[struct {
			Character string `json:"character"`
			ID        string `json:"id"`
			On        bool   `json:"on"`
		}](r)
		if err != nil {
			return err
		}
		if req.Character == "" {
			return errors.New("pick a character first")
		}
		return update(func(l *trigger.Library, sw *trigger.Switches) error {
			if _, f, t := l.Find(req.ID); req.ID == "" || f == nil && t == nil {
				return errors.New("it is gone")
			}
			sw.Set(req.Character, req.ID, req.On)
			return nil
		})
	})
	change("copy-switches", func(r *http.Request, _ *TriggerLibrary) error {
		req, err := decodeBody[struct{ From, To string }](r)
		if err != nil {
			return err
		}
		if req.From == "" || req.To == "" || req.From == req.To {
			return errors.New("pick two characters")
		}
		return update(func(_ *trigger.Library, sw *trigger.Switches) error {
			sw.Copy(req.From, req.To)
			return nil
		})
	})
	change("import", func(r *http.Request, out *TriggerLibrary) error {
		// The name of a GINA package is the name of its folder.
		name := filepath.Base(filepath.FromSlash(strings.ReplaceAll(r.URL.Query().Get("name"), `\`, "/")))
		dir, err := os.MkdirTemp("", "eqlytics-import-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, safeFile(name))
		if err := saveUpload(r, path, maxUpload); err != nil {
			return err
		}
		p, err := trigger.ReadPack(path)
		if err != nil {
			return err
		}
		res, err := s.triggers.store.Import(p, r.URL.Query().Get("into"))
		out.Imported = &res
		return err
	})
	change("starter", func(r *http.Request, out *TriggerLibrary) error {
		req, err := decodeBody[struct{ Character string }](r)
		if err != nil {
			return err
		}
		res, err := s.triggers.store.AddStarter(req.Character)
		out.Imported = &res
		return err
	})
	change("sound", func(r *http.Request, out *TriggerLibrary) error {
		dir, err := os.MkdirTemp("", "eqlytics-sound-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		name := safeFile(r.URL.Query().Get("name"))
		path := filepath.Join(dir, name)
		if err := saveUpload(r, path, trigger.MaxSoundFile); err != nil {
			return err
		}
		if _, err := sound.Load(path); err != nil {
			return err
		}
		out.Saved, err = s.triggers.store.AddSound(path)
		return err
	})

	mux.HandleFunc("POST /api/triggers/export", func(w http.ResponseWriter, r *http.Request) {
		req, err := decodeBody[struct {
			ID string `json:"id"`
		}](r)
		var path string
		if err == nil {
			path, err = s.exportPack(req.ID)
		}
		if err != nil {
			httpError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]string{"path": path})
	})
	mux.HandleFunc("POST /api/triggers/line", func(w http.ResponseWriter, r *http.Request) { s.previewTrigger(w, r, false) })
	mux.HandleFunc("POST /api/triggers/preview", func(w http.ResponseWriter, r *http.Request) { s.previewTrigger(w, r, true) })
	mux.HandleFunc("POST /api/triggers/test", s.testTrigger)
}

func saveUpload(r *http.Request, path string, limit int64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r.Body, limit+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if n > limit {
		return fmt.Errorf("the file is larger than %d MB", limit>>20)
	}
	return nil
}

var unsafeFile = regexp.MustCompile(`[/\\:*?"<>|\x00-\x1f]+`)

// safeFile makes a name that both systems accept for a file.
func safeFile(name string) string {
	name = strings.Trim(unsafeFile.ReplaceAllString(name, "-"), " .-")
	if r := []rune(name); len(r) > 100 {
		// Keep the extension.
		name = string(r[:60]) + string(r[len(r)-30:])
	}
	if name == "" {
		name = "triggers"
	}
	return name
}

// exportPack writes a pack to the Downloads folder. The desktop window cannot
// download files the way a browser does.
func (s *Server) exportPack(id string) (string, error) {
	p, err := s.triggers.store.Export(id)
	if err != nil {
		return "", err
	}
	dir, err := downloadsDir()
	if err != nil {
		return "", err
	}
	name := safeFile(p.Folder.Name)
	for n := 1; ; n++ {
		path := filepath.Join(dir, name+trigger.PackExt)
		if n > 1 {
			path = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", name, n, trigger.PackExt))
		}
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return path, p.Write(path)
		} else if err != nil {
			return "", err
		}
	}
}

// previewTrigger tests a trigger that need not be saved on one line.
func (s *Server) previewTrigger(w http.ResponseWriter, r *http.Request, play bool) {
	req, err := decodeBody[struct {
		Trigger   *trigger.Trigger `json:"trigger"`
		Line      string           `json:"line"`
		Character string           `json:"character"`
	}](r)
	if err != nil || req.Trigger == nil {
		httpError(w, http.StatusBadRequest, errors.New("no trigger"))
		return
	}
	line := req.Line
	if _, body, err := logline.Split(line); err == nil {
		line = body // pasted with its time
	}
	name, _, _ := strings.Cut(req.Character, "_")
	res, events, err := trigger.Preview(req.Trigger, line, name)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	if play {
		for _, ev := range events {
			if ev.Timer != nil {
				s.triggers.alerts.hud.ShowTimer(*ev.Timer)
				continue
			}
			s.triggers.alerts.handle(ev)
		}
	}
	writeJSON(w, map[string]any{"matches": res.Matches, "captured": res.Captured, "events": events})
}

// TriggerHit is a line of the log on which a trigger did something.
type TriggerHit struct {
	At     time.Time       `json:"at"`
	Line   string          `json:"line"`
	Events []trigger.Event `json:"events"`
}

// maxHits is how many of the newest hits a test returns.
const maxHits = 200

// testTrigger runs a trigger that need not be saved over a log.
func (s *Server) testTrigger(w http.ResponseWriter, r *http.Request) {
	log, err := s.pickLog(r)
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	req, err := decodeBody[struct {
		Trigger *trigger.Trigger `json:"trigger"`
	}](r)
	if err == nil && req.Trigger == nil {
		err = errors.New("no trigger")
	}
	if err == nil {
		err = req.Trigger.Validate()
	}
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	req.Trigger.ID = "test"
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	start, total, hits := time.Now(), 0, []TriggerHit{}
	res, err := trigger.TestLog(ctx, []*trigger.Trigger{req.Trigger}, log, func(at time.Time, line string, events []trigger.Event) {
		if line == "" {
			return
		}
		total++
		if len(hits) == 2*maxHits {
			hits = slices.Delete(hits, 0, maxHits)
		}
		hits = append(hits, TriggerHit{at, line, events})
	})
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	if n := len(hits) - maxHits; n > 0 {
		hits = hits[n:]
	}
	slices.Reverse(hits)
	writeJSON(w, map[string]any{"total": total, "hits": hits, "lines": res.Lines, "files": res.Files,
		"problems": res.Problems, "ms": time.Since(start).Milliseconds()})
}
