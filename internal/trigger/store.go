package trigger

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store keeps the library, the switches and the sound files in a folder:
//
//	triggers.json     Library
//	characters.json   Switches
//	sounds/           the player's own sound files
//
// The files may also be edited by hand or by another Eqlytics; Changed tells.
type Store struct {
	Dir string

	mu    sync.Mutex
	lib   *Library
	sw    *Switches
	stamp [2]fileStamp
	bad   error // the files on disk cannot be used; lib and sw are older
}

type fileStamp struct {
	mod  time.Time
	size int64
}

const (
	libraryFile  = "triggers.json"
	switchesFile = "characters.json"
	soundsDir    = "sounds"
)

// OpenStore reads the files in dir; missing ones are empty.
func OpenStore(dir string) (*Store, error) {
	s := &Store{Dir: dir}
	return s, s.reload()
}

func (s *Store) stamps() (out [2]fileStamp) {
	for i, name := range []string{libraryFile, switchesFile} {
		if fi, err := os.Stat(filepath.Join(s.Dir, name)); err == nil {
			out[i] = fileStamp{fi.ModTime(), fi.Size()}
		}
	}
	return out
}

// Changed reads the files again when something else changed them. On an error
// the store keeps what it had, and reports the error once per change.
func (s *Store) Changed() (bool, error) {
	s.mu.Lock()
	same := s.stamp == s.stamps()
	s.mu.Unlock()
	if same {
		return false, nil
	}
	err := s.reload()
	return err == nil, err
}

func (s *Store) reload() (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() { s.bad = err }()
	s.stamp = s.stamps()
	lib, sw := &Library{Format: Format}, &Switches{Format: Format}
	if err := readJSON(filepath.Join(s.Dir, libraryFile), lib); err != nil {
		return err
	}
	if err := lib.Validate(); err != nil {
		return fmt.Errorf("%s: %w", libraryFile, err)
	}
	if err := readJSON(filepath.Join(s.Dir, switchesFile), sw); err != nil {
		return err
	}
	if sw.Format > Format {
		return fmt.Errorf("%s: made by a newer Eqlytics; update to open it", switchesFile)
	}
	s.lib, s.sw = lib, sw
	return nil
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte("\ufeff")), v); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return nil
}

// Active returns copies of the triggers that run for the character.
func (s *Store) Active(character string) []*Trigger {
	lib, sw := s.Get()
	return lib.Active(sw, character)
}

// Get returns copies of the library and the switches.
func (s *Store) Get() (*Library, *Switches) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.lib), clone(s.sw)
}

func clone[T any](v *T) *T {
	out := new(T)
	if v == nil {
		return out
	}
	b, _ := json.Marshal(v)
	json.Unmarshal(b, out)
	return out
}

// Update changes the library and the switches through fn and saves them.
// Nothing changes when fn or the check of the result fails.
func (s *Store) Update(fn func(*Library, *Switches) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bad != nil { // saving would overwrite what the player wrote by hand
		return fmt.Errorf("the trigger files cannot be read; correct them first: %w", s.bad)
	}
	if s.stamp != s.stamps() {
		return errors.New("the trigger files were changed outside this program; try again")
	}
	lib, sw := clone(s.lib), clone(s.sw)
	if err := fn(lib, sw); err != nil {
		return err
	}
	lib.Format, sw.Format = Format, Format
	if err := lib.Validate(); err != nil {
		return err
	}
	// Choices about things that are gone would come back with a new import.
	known := map[string]bool{}
	lib.Root.Walk(func(_ []*Folder, f *Folder, t *Trigger) {
		if f != nil {
			known[f.ID] = true
		} else {
			known[t.ID] = true
		}
	})
	for _, choices := range sw.Characters {
		for id := range choices {
			if !known[id] {
				delete(choices, id)
			}
		}
	}
	if err := writeJSON(filepath.Join(s.Dir, libraryFile), lib); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(s.Dir, switchesFile), sw); err != nil {
		return err
	}
	s.lib, s.sw, s.stamp = lib, sw, s.stamps()
	return nil
}

func writeJSON(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep (?<name>) readable
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return writeFile(path, buf.Bytes())
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// SoundPath is where the sound file with that name lies.
func (s *Store) SoundPath(file string) string { return filepath.Join(s.Dir, soundsDir, file) }
