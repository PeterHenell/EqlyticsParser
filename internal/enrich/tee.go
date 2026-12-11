package enrich

import "github.com/PeterHenell/EqlyticsParser/internal/model"

// Tee forwards to several sinks in order; the first error stops it.
type Tee []Sink

// Event implements Sink.
func (t Tee) Event(ev *model.Event) error {
	for _, s := range t {
		if err := s.Event(ev); err != nil {
			return err
		}
	}
	return nil
}

// CombatStart implements Sink.
func (t Tee) CombatStart(c *Combat) error {
	for _, s := range t {
		if err := s.CombatStart(c); err != nil {
			return err
		}
	}
	return nil
}

// CombatEnd implements Sink.
func (t Tee) CombatEnd(c *Combat) error {
	for _, s := range t {
		if err := s.CombatEnd(c); err != nil {
			return err
		}
	}
	return nil
}

// EncounterEnd implements Sink.
func (t Tee) EncounterEnd(e *Encounter) error {
	for _, s := range t {
		if err := s.EncounterEnd(e); err != nil {
			return err
		}
	}
	return nil
}
