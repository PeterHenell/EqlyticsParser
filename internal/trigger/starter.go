package trigger

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
)

//go:embed starter.json
var starterJSON []byte

// StarterID is the id of the starter set's folder.
const StarterID = "starter"

// Starter returns the triggers that come with the program. Some of them are
// off until the player wants them.
func Starter() (*Pack, error) {
	p := &Pack{keepOn: true}
	if err := json.Unmarshal(starterJSON, p); err != nil {
		return nil, err
	}
	return p, validate(&Folder{Folders: []*Folder{p.Folder}})
}

// AddStarter puts the starter set into the library, and switches it on for
// character unless that is "".
func (s *Store) AddStarter(character string) (ImportResult, error) {
	lib, _ := s.Get()
	if _, have, _ := lib.Find(StarterID); have != nil {
		return ImportResult{}, fmt.Errorf("the starter set is there already, as %q", have.Name)
	}
	p, err := Starter()
	if err != nil {
		return ImportResult{}, errors.Join(errors.New("the starter set is damaged"), err)
	}
	res, err := s.Import(p, "")
	if err != nil || character == "" {
		return res, err
	}
	return res, s.Update(func(_ *Library, sw *Switches) error {
		sw.Set(character, StarterID, true)
		return nil
	})
}
