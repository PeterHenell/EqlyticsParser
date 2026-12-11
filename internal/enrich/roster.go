package enrich

import (
	"bufio"
	"io"
	"regexp"
	"strings"
	"unicode"
)

// Player is a roster entry.
type Player struct {
	Name  string `json:"name"`
	Level int    `json:"level,omitempty"`
	Class string `json:"class,omitempty"`
	// Source says how the player became known: roster, raid, chat, who,
	// self, heal (healed by / healed a known friendly).
	Source string `json:"source"`
}

// ReadRoster reads a guild dump (/outputfile guild: Name, Level, Class, Rank,
// ... tab separated) or a raid dump (/outputfile raid: Group, Name, Level,
// Class, ...). The two are told apart per line by whether the first column
// is a number.
func ReadRoster(r io.Reader) ([]Player, error) {
	var out []Player
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		cols := strings.Split(strings.TrimRight(sc.Text(), "\r"), "\t")
		if len(cols) > 0 && isDigits(cols[0]) {
			cols = cols[1:] // raid dump: drop group number
		}
		if len(cols) == 0 || !isPlayerName(cols[0]) {
			continue
		}
		p := Player{Name: cols[0], Source: "roster"}
		if len(cols) > 1 {
			p.Level = atoi(cols[1])
		}
		if len(cols) > 2 {
			p.Class = cols[2]
		}
		out = append(out, p)
	}
	return out, sc.Err()
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// isPlayerName: player names are one capitalised word of letters.
func isPlayerName(s string) bool {
	if len(s) < 3 || !unicode.IsUpper(rune(s[0])) {
		return false
	}
	for _, c := range s[1:] {
		if !unicode.IsLower(c) {
			return false
		}
	}
	return true
}

var petRe = regexp.MustCompile("^(.+?)`s (?:pet|warder|ward|familiar|Mount|mount)$")

// PetOwner returns the owner of a pet-like actor ("Stormfur`s pet" ->
// "Stormfur"), or "" when the name is not a pet.
func PetOwner(name string) string {
	if m := petRe.FindStringSubmatch(name); m != nil {
		return m[1]
	}
	return ""
}
