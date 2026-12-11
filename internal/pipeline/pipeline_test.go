package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/enrich"
	"github.com/PeterHenell/EqlyticsParser/internal/model"
)

type countSink struct {
	mu         sync.Mutex
	events     int
	ends       []enrich.Combat
	encounters int
}

func (s *countSink) Event(*model.Event) error         { s.mu.Lock(); s.events++; s.mu.Unlock(); return nil }
func (s *countSink) CombatStart(*enrich.Combat) error { return nil }
func (s *countSink) CombatEnd(c *enrich.Combat) error {
	s.mu.Lock()
	s.ends = append(s.ends, *c)
	s.mu.Unlock()
	return nil
}
func (s *countSink) EncounterEnd(*enrich.Encounter) error {
	s.mu.Lock()
	s.encounters++
	s.mu.Unlock()
	return nil
}

func (s *countSink) nEnds() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.ends) }

func TestRunExcerpt(t *testing.T) {
	in, err := os.ReadFile("../../testdata/sample-excerpt.txt")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "eqlog_Anamorf_aradune.txt")
	if err := os.WriteFile(p, in, 0o644); err != nil {
		t.Fatal(err)
	}
	s := &countSink{}
	res, err := Run(context.Background(), Config{Path: p, Enrich: enrich.Config{Character: "Anamorf", Server: "aradune"}}, s)
	if err != nil {
		t.Fatal(err)
	}
	if res.Lines != 3166 || res.Malformed != 0 || s.events != 3166 {
		t.Errorf("lines %d malformed %d events %d", res.Lines, res.Malformed, s.events)
	}
	if len(s.ends) == 0 || s.encounters == 0 {
		t.Errorf("no fights found: %d combats, %d encounters", len(s.ends), s.encounters)
	}
	// Ids are line numbers, so a second run gives identical ids.
	s2 := &countSink{}
	if _, err := Run(context.Background(), Config{Path: p, Enrich: enrich.Config{Character: "Anamorf"}}, s2); err != nil {
		t.Fatal(err)
	}
	for i := range s.ends {
		if s.ends[i].CombatID != s2.ends[i].CombatID || s.ends[i].LogID != s2.ends[i].LogID {
			t.Fatalf("combat %d differs between runs", i)
		}
	}
}

// Following a quiet log closes fights once the wall clock passes the gap.
func TestFollowIdleClosesFight(t *testing.T) {
	p := filepath.Join(t.TempDir(), "eqlog_Bob_xegony.txt")
	line := "[Tue Aug 15 21:00:00 2023] You slash a rat for 10 points of damage.\n"
	if err := os.WriteFile(p, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	now := time.Date(2023, 8, 15, 21, 0, 5, 0, time.UTC)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	s := &countSink{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := Run(ctx, Config{Path: p, Follow: true, Poll: 5 * time.Millisecond, Now: clock,
			Enrich: enrich.Config{Character: "Bob"}}, s)
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	if s.nEnds() != 0 {
		t.Fatal("fight closed before the gap")
	}
	mu.Lock()
	now = now.Add(time.Minute)
	mu.Unlock()
	deadline := time.Now().Add(3 * time.Second)
	for s.nEnds() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s.nEnds() != 1 || s.ends[0].EndReason != "gap" {
		t.Fatalf("ends %+v", s.ends)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run: %v", err)
	}
}
