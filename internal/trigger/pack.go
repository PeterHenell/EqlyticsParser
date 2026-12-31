package trigger

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// PackExt is the extension of a pack: a zip file with pack.json and the
// sound files its triggers use. It holds data only.
const PackExt = ".eqtriggers"

// Pack is a folder made for sharing.
type Pack struct {
	Format int     `json:"format"`
	Folder *Folder `json:"folder"`
	// Sounds are the files the triggers use, by name.
	Sounds map[string][]byte `json:"-"`
	// Notes say what could not be taken over (GINA).
	Notes []string `json:"-"`
	// keepOn leaves the switches inside as the pack has them.
	keepOn bool
}

const (
	packFile    = "pack.json"
	maxPackJSON = 32 << 20
	maxSounds   = 200 << 20
)

// MaxSoundFile is the size limit of one sound file.
const MaxSoundFile = 16 << 20

// Export makes a pack of a folder, or of one trigger, which then lies in a
// folder with its name.
func (s *Store) Export(id string) (*Pack, error) {
	lib, _ := s.Get()
	_, f, t := lib.Find(id)
	switch {
	case t != nil:
		// The same id each time, so a second import finds the folder.
		f = &Folder{ID: shortHash("pack of " + t.ID), Name: t.Name, On: true, Triggers: []*Trigger{t}}
	case f == &lib.Root:
		f = &Folder{ID: NewID(), Name: "Triggers", On: true, Folders: f.Folders, Triggers: f.Triggers}
	case f == nil:
		return nil, fmt.Errorf("there is no trigger or folder %q", id)
	}
	p := &Pack{Format: Format, Folder: f, Sounds: map[string][]byte{}}
	for _, file := range p.soundFiles() {
		b, err := os.ReadFile(s.SoundPath(file))
		if err != nil {
			return nil, fmt.Errorf("a sound file is missing: %w", err)
		}
		p.Sounds[file] = b
	}
	return p, nil
}

func (p *Pack) soundFiles() []string {
	var out []string
	p.Folder.Walk(func(_ []*Folder, _ *Folder, t *Trigger) {
		if t == nil {
			return
		}
		for _, a := range t.actions() {
			if a.Sound != nil && a.Sound.File != "" && !slices.Contains(out, a.Sound.File) {
				out = append(out, a.Sound.File)
			}
		}
	})
	return out
}

// Write saves the pack as a file.
func (p *Pack) Write(path string) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(packFile)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(p); err != nil {
		return err
	}
	for _, name := range p.soundFiles() {
		w, err := zw.Create(soundsDir + "/" + name)
		if err != nil {
			return err
		}
		if _, err := w.Write(p.Sounds[name]); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return writeFile(path, buf.Bytes())
}

// ReadPack opens a pack, or a GINA package (.gtp), without changing anything.
func ReadPack(path string) (*Pack, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("%s is not a trigger pack: %w", filepath.Base(path), err)
	}
	defer zr.Close()
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	if f := files[packFile]; f != nil {
		return readPack(f, files)
	}
	for name, f := range files {
		if strings.EqualFold(name, "ShareData.xml") {
			b, err := readZip(f, maxPackJSON)
			if err != nil {
				return nil, err
			}
			return parseGINA(b, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
		}
	}
	return nil, fmt.Errorf("%s is not a trigger pack", filepath.Base(path))
}

func readPack(f *zip.File, files map[string]*zip.File) (*Pack, error) {
	b, err := readZip(f, maxPackJSON)
	if err != nil {
		return nil, err
	}
	p := &Pack{Sounds: map[string][]byte{}}
	if err := json.Unmarshal(b, p); err != nil {
		return nil, fmt.Errorf("the pack is damaged: %w", err)
	}
	if p.Format > Format {
		return nil, errors.New("the pack was made by a newer Eqlytics; update to open it")
	}
	if p.Folder == nil {
		return nil, errors.New("the pack is empty")
	}
	if err := validate(&Folder{Folders: []*Folder{p.Folder}}); err != nil {
		return nil, fmt.Errorf("the pack cannot be used: %w", err)
	}
	total := 0
	for _, name := range p.soundFiles() { // names were checked
		zf := files[soundsDir+"/"+name]
		if zf == nil {
			return nil, fmt.Errorf("the pack lacks its sound file %s", name)
		}
		b, err := readZip(zf, MaxSoundFile)
		if err != nil {
			return nil, err
		}
		if total += len(b); total > maxSounds {
			return nil, errors.New("the pack's sound files are too large")
		}
		p.Sounds[name] = b
	}
	return p, nil
}

func readZip(f *zip.File, limit int64) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = fmt.Errorf("%s in the pack is too large", f.Name)
	}
	return b, err
}

// ImportResult counts what an import did.
type ImportResult struct {
	Folder  string   `json:"folder"` // id of the pack's folder in the library
	Added   int      `json:"added"`
	Updated int      `json:"updated"`
	Notes   []string `json:"notes,omitempty"`
}

// Import adds a pack to the folder with id into ("" = the top level). What
// was imported before is updated wherever it lies now and keeps its
// switches. A new pack's folder is off for every character; what is inside
// is on, so that one switch turns the pack on.
func (s *Store) Import(p *Pack, into string) (ImportResult, error) {
	res := ImportResult{Notes: p.Notes}
	pack := clone(p.Folder)
	pack.On = false
	pack.Walk(func(above []*Folder, f *Folder, t *Trigger) {
		if p.keepOn {
			return
		}
		if t != nil {
			t.On = true
		} else if len(above) > 0 {
			f.On = true
		}
	})
	if err := s.saveSounds(p, pack); err != nil {
		return res, err
	}
	err := s.Update(func(l *Library, _ *Switches) error {
		_, dst, _ := l.Find(into)
		if dst == nil {
			return fmt.Errorf("there is no folder %q", into)
		}
		var merge func(f, dst *Folder)
		merge = func(f, dst *Folder) {
			_, have, _ := l.Find(f.ID)
			if have == nil {
				have = &Folder{ID: f.ID, On: f.On}
				dst.Folders = append(dst.Folders, have)
			}
			have.Name, have.Comment = f.Name, f.Comment
			for _, t := range f.Triggers {
				if _, _, old := l.Find(t.ID); old != nil {
					on := old.On
					*old = *t
					old.On = on
					res.Updated++
				} else {
					have.Triggers = append(have.Triggers, t)
					res.Added++
				}
			}
			for _, sub := range f.Folders {
				merge(sub, have)
			}
		}
		merge(pack, dst)
		res.Folder = pack.ID
		return nil
	})
	return res, err
}

// saveSounds writes the pack's sound files. One whose name is taken by a
// different sound gets another name, in f too.
func (s *Store) saveSounds(p *Pack, f *Folder) error {
	renamed := map[string]string{}
	for name, b := range p.Sounds {
		file, err := s.saveSound(name, b)
		if err != nil {
			return err
		}
		if file != name {
			renamed[name] = file
		}
	}
	f.Walk(func(_ []*Folder, _ *Folder, t *Trigger) {
		if t == nil {
			return
		}
		for _, a := range t.actions() {
			if a.Sound != nil && renamed[a.Sound.File] != "" {
				a.Sound.File = renamed[a.Sound.File]
			}
		}
	})
	return nil
}

// saveSound writes a sound file and returns the name it got.
func (s *Store) saveSound(name string, b []byte) (string, error) {
	old, err := os.ReadFile(s.SoundPath(name))
	if err == nil && bytes.Equal(old, b) {
		return name, nil
	}
	if err == nil {
		ext := filepath.Ext(name)
		sum := sha256.Sum256(b)
		name = strings.TrimSuffix(name, ext) + "-" + hex.EncodeToString(sum[:4]) + ext
	}
	return name, writeFile(s.SoundPath(name), b)
}

// AddSound copies a sound file to the player's own and returns its name there.
func (s *Store) AddSound(path string) (string, error) {
	name := filepath.Base(path)
	if !fileRe.MatchString(name) {
		return "", fmt.Errorf("%q is not a WAV, MP3 or Ogg file", name)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return s.saveSound(name, b)
}

// SoundFiles lists the player's own sound files.
func (s *Store) SoundFiles() []string {
	out := []string{}
	files, _ := os.ReadDir(filepath.Join(s.Dir, soundsDir))
	for _, f := range files {
		if !f.IsDir() && fileRe.MatchString(f.Name()) {
			out = append(out, f.Name())
		}
	}
	return out
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}
