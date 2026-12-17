package enrich

import "github.com/PeterHenell/EqlyticsParser/internal/model"

// holdSink delays a melee hit (and the melee lifetap heals logged right
// after it) until the next other event, because emulator servers log the
// crit for a hit on its own line after the hit:
//
//	You crush Lord Yelinak for 18067 points of damage.
//	You have been healed for 8194 points of damage.
//	Flow lands a Crippling Blow!(18067)
//
// Every other record flushes the held events first, so order is kept.
type holdSink struct {
	next Sink
	off  bool // pass everything straight on
	q    []*model.Event
}

func (h *holdSink) flush() error {
	q := h.q
	h.q = nil
	for _, ev := range q {
		if err := h.next.Event(ev); err != nil {
			return err
		}
	}
	return nil
}

func (h *holdSink) Event(ev *model.Event) error {
	switch {
	case h.off:
		return h.next.Event(ev)
	case ev.Type == model.Melee && ev.Amount > 0:
		if err := h.flush(); err != nil {
			return err
		}
		c := *ev
		h.q = []*model.Event{&c}
		return nil
	case len(h.q) > 0 && ev.IsHeal() && ev.Spell == model.MeleeLifetap:
		c := *ev
		h.q = append(h.q, &c)
		return nil
	}
	if err := h.flush(); err != nil {
		return err
	}
	return h.next.Event(ev)
}

func (h *holdSink) CombatStart(c *Combat) error {
	if err := h.flush(); err != nil {
		return err
	}
	return h.next.CombatStart(c)
}

func (h *holdSink) CombatEnd(c *Combat) error {
	if err := h.flush(); err != nil {
		return err
	}
	return h.next.CombatEnd(c)
}

func (h *holdSink) EncounterEnd(enc *Encounter) error {
	if err := h.flush(); err != nil {
		return err
	}
	return h.next.EncounterEnd(enc)
}

// markCrit gives the held hit that crit names (same attacker, second and
// amount) the Critical modifier and any the crit line carries ("Crippling
// Blow").
func (h *holdSink) markCrit(crit *model.Event) {
	if len(h.q) == 0 {
		return
	}
	hit := h.q[0]
	if hit.Source != crit.Source || !hit.TS.Equal(crit.TS) || hit.Amount != crit.Amount {
		return
	}
	for _, m := range append([]string{"Critical"}, crit.Modifiers...) {
		if !contains(hit.Modifiers, m) {
			hit.Modifiers = append(hit.Modifiers, m)
		}
	}
}

// Flush sends on events held back to wait for their crit line. Call it
// before saving the read position, so a resume does not skip them.
func (e *Enricher) Flush() error { return e.hold.flush() }

// markSpellCrit: "X delivers a critical blast! (N) (Spell)" comes a few
// lines before X's damage with Spell in the same second (heals and emotes
// can sit between). That damage gets the Critical modifier; it can be less
// than N when a rune or spell shield absorbed part of it.
func (e *Enricher) markSpellCrit(ev *model.Event) {
	if ev.Type == model.Crit && ev.Verb == "spell" {
		c := *ev
		e.critSpells[ev.Source] = &c
		return
	}
	if !ev.IsDamage() || ev.Type == model.Melee || ev.Source == "" {
		return
	}
	c := e.critSpells[ev.Source]
	if c == nil {
		return
	}
	if !c.TS.Equal(ev.TS) {
		delete(e.critSpells, ev.Source)
		return
	}
	if (c.Spell == "" || c.Spell == ev.Spell) && ev.Amount <= c.Amount {
		delete(e.critSpells, ev.Source)
		if !contains(ev.Modifiers, "Critical") {
			ev.Modifiers = append(ev.Modifiers, "Critical")
		}
	}
}
