package trigger

import (
	"maps"
	"strings"
)

// Switches is the content of characters.json: the choices each character has
// made, by trigger or folder id. Without a choice, the trigger's or folder's
// own On counts.
type Switches struct {
	Format     int                        `json:"format"`
	Characters map[string]map[string]bool `json:"characters"`
}

// CharacterKey names a character in Switches, e.g. Anamorf_aradune.
func CharacterKey(character, server string) string {
	if character == "" {
		return ""
	}
	return strings.ToUpper(character[:1]) + strings.ToLower(character[1:]) + "_" + strings.ToLower(server)
}

// On is the switch of one trigger or folder, whatever the folders above say.
func (s *Switches) On(character, id string, def bool) bool {
	if on, ok := s.Characters[character][id]; ok {
		return on
	}
	return def
}

// Set stores a character's choice.
func (s *Switches) Set(character, id string, on bool) {
	if s.Characters == nil {
		s.Characters = map[string]map[string]bool{}
	}
	if s.Characters[character] == nil {
		s.Characters[character] = map[string]bool{}
	}
	s.Characters[character][id] = on
}

// Copy gives a character the choices of another one.
func (s *Switches) Copy(from, to string) {
	if s.Characters == nil {
		s.Characters = map[string]map[string]bool{}
	}
	s.Characters[to] = maps.Clone(s.Characters[from])
}

// Active returns the triggers that run for the character: those that are on
// and whose folders are all on.
func (l *Library) Active(s *Switches, character string) []*Trigger {
	var out []*Trigger
	var walk func(f *Folder)
	walk = func(f *Folder) {
		for _, t := range f.Triggers {
			if s.On(character, t.ID, t.On) {
				out = append(out, t)
			}
		}
		for _, sub := range f.Folders {
			if s.On(character, sub.ID, sub.On) {
				walk(sub)
			}
		}
	}
	walk(&l.Root)
	return out
}
