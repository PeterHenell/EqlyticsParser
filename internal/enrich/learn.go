package enrich

import (
	"strings"

	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

// Learner finds player names across a whole log before enrichment starts, so
// the first fights of a log are attributed as well as the last ones.
//
// Seeds are certain sources (the log owner, raid join/leave, guild/raid/group
// chat, /who). Heals then spread friendliness: anyone who heals, or is healed
// by, a friendly (other than themselves) is a player too. Collecting the heal
// pairs first and spreading afterwards makes the result independent of the
// order of lines.
//
// Heals alone are not enough: the log shows some damage spells as heals on
// the enemy ("Stormfur healed Thornbustle for ..."). So damage is counted
// too, and a name that exchanges damage with a certain player at least
// hostileMin times is never made friendly through heals.
type Learner struct {
	self    string
	players map[string]*Player
	edges   map[string]map[string]bool
	damage  map[[2]string]int // {a, b} -> damage events between a and b (either direction)
}

const hostileMin = 3

// NewLearner starts with the log owner and an optional roster.
func NewLearner(self string, roster []Player) *Learner {
	l := &Learner{self: self, players: map[string]*Player{}, edges: map[string]map[string]bool{}, damage: map[[2]string]int{}}
	for i := range roster {
		p := roster[i]
		l.players[p.Name] = &p
	}
	if self != "" {
		l.add(self, "self")
	}
	return l
}

func (l *Learner) add(name, source string) *Player {
	if !isPlayerName(name) {
		return nil
	}
	if p, ok := l.players[name]; ok {
		return p
	}
	p := &Player{Name: name, Source: source}
	l.players[name] = p
	return p
}

// Wants is a cheap filter: lines that cannot teach anything are skipped
// before parsing.
func Wants(body string) bool {
	return strings.Contains(body, " healed ") || strings.Contains(body, " damage") || strings.Contains(body, " the raid.") ||
		strings.Contains(body, ", '") || strings.HasPrefix(body, "[") || strings.HasPrefix(body, " [")
}

// Observe takes one parsed event.
func (l *Learner) Observe(ev *model.Event) {
	src, tgt := ev.Source, ev.Target
	if src == model.Self {
		src = l.self
	}
	if tgt == model.Self {
		tgt = l.self
	}
	if ev.IsDamage() {
		if src != "" && tgt != "" {
			a, b := ownerOrSelf(src), ownerOrSelf(tgt)
			if a != b {
				if a > b {
					a, b = b, a
				}
				l.damage[[2]string{a, b}]++
			}
		}
		return
	}
	switch ev.Type {
	case model.Raid:
		l.add(src, "raid")
	case model.Who:
		if p := l.add(src, "who"); p != nil && ev.Verb != "" {
			p.Class, p.Level = ev.Verb, int(ev.Amount)
		}
	case model.Chat:
		if strings.Contains(ev.Raw, " tells the guild, ") || strings.Contains(ev.Raw, " tells the raid, ") ||
			strings.Contains(ev.Raw, " tells the group, ") {
			l.add(src, "chat")
		}
	case model.Heal, model.HoT:
		if src == "" || tgt == "" || src == tgt || src == "The gods" {
			return
		}
		// Pets heal and are healed by their owners; link the owner instead.
		if o := PetOwner(src); o != "" {
			src = o
		}
		if o := PetOwner(tgt); o != "" {
			tgt = o
		}
		if src == tgt || !isPlayerName(src) || !isPlayerName(tgt) {
			return
		}
		l.link(src, tgt)
		l.link(tgt, src)
	}
}

func (l *Learner) link(a, b string) {
	m := l.edges[a]
	if m == nil {
		m = map[string]bool{}
		l.edges[a] = m
	}
	m[b] = true
}

func ownerOrSelf(name string) string {
	if o := PetOwner(name); o != "" {
		return o
	}
	return canonical(name)
}

// Players spreads friendliness along heal links and returns everyone known.
// Names learned through heals that then turn out to trade damage with the
// friendly side at least hostileMin times are dropped, and the spread is
// redone without them, until nothing changes.
func (l *Learner) Players() []Player {
	certain := map[string]bool{}
	for n := range l.players {
		certain[n] = true
	}
	hostile := map[string]bool{}
	var known map[string]bool
	for round := 0; round < 10; round++ {
		known = map[string]bool{}
		var queue []string
		for n := range certain {
			known[n] = true
			queue = append(queue, n)
		}
		for len(queue) > 0 {
			n := queue[0]
			queue = queue[1:]
			for m := range l.edges[n] {
				if !known[m] && !hostile[m] {
					known[m] = true
					queue = append(queue, m)
				}
			}
		}
		score := map[string]int{}
		for k, c := range l.damage {
			if known[k[0]] && known[k[1]] {
				score[k[0]] += c
				score[k[1]] += c
			}
		}
		changed := false
		for n, c := range score {
			if c >= hostileMin && !certain[n] && !hostile[n] {
				hostile[n], changed = true, true
			}
		}
		if !changed {
			break
		}
	}
	for n := range known {
		if !certain[n] {
			l.add(n, "heal")
		}
	}
	out := make([]Player, 0, len(l.players))
	for _, p := range l.players {
		out = append(out, *p)
	}
	return out
}
