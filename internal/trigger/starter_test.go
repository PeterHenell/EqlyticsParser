package trigger

import (
	"context"
	"os"
	"sort"
	"testing"
	"time"
)

// Lines as the live servers and an emulator write them.
func TestStarter(t *testing.T) {
	p, err := Starter()
	if err != nil {
		t.Fatal(err)
	}
	var all []*Trigger
	p.Folder.Walk(func(_ []*Folder, _ *Folder, t *Trigger) {
		if t != nil {
			all = append(all, t)
		}
	})
	seen := map[string]bool{}
	for line, want := range map[string]string{
		"a racnar has become ENRAGED.":                                       "a racnar is ENRAGED",
		"Stroma`s pet has become ENRAGED.":                                   "",
		"an elder wyvern goes on a RAMPAGE!":                                 "RAMPAGE: an elder wyvern",
		"Vulak`Aerr goes on a WILD RAMPAGE!":                                 "RAMPAGE: Vulak`Aerr",
		"Cazic-Thule begins casting Death Touch.":                            "DEATH TOUCH: Cazic-Thule",
		"You have been summoned!":                                            "SUMMONED",
		"You are stunned!":                                                   "STUNNED",
		"Your spell is interrupted.":                                         "Interrupted",
		"Your Pyre of Nos Rk. III spell is interrupted.":                     "Interrupted",
		"Sisi's spell is interrupted.":                                       "",
		"Your spell fizzles!":                                                "Fizzle",
		"Your Demise Rk. III spell fizzles!":                                 "Fizzle",
		"Sisi's spell fizzles!":                                              "",
		"A vault sentry resisted your Demise Rk. III!":                       "Resisted: Demise Rk. III",
		"Your target resisted the Divine Stun spell.":                        "Resisted: Divine Stun",
		"A vault sentry resisted Truffles's Frostcall!":                      "",
		"Insufficient Mana to cast this spell!":                              "Not enough mana",
		"a rock golem has been awakened by Flow.":                            "a rock golem is AWAKE (Flow)",
		"Your Call of Challenge spell has worn off of a rock golem.":         "Call of Challenge is off a rock golem",
		"Your pet's Twincast Effect III spell has worn off.":                 "",
		"You feel yourself starting to appear.":                              "INVISIBILITY IS ENDING",
		"You feel as if you are about to fall.":                              "LEVITATION IS ENDING",
		"Flow has fallen to the ground.":                                     "FEIGN FAILED",
		"Thawak has fallen to the ground.":                                   "",
		"Widdie tells you, 'ikr?'":                                           "Widdie: ikr?",
		"Gebn tells you, 'Attacking a rock golem Master.'":                   "",
		"Flow tells you, 'Come back soon!'":                                  "",
		"Clerk tells you, 'I'll give you 1 copper for the Sphinx Hide.'":     "",
		"Wawa invites you to join a raid.  Would you like to join?":          "Wawa invites you to a raid",
		"Haen invites you to join a group.":                                  "Haen invites you to a group",
		"You have been offered a resurrection.":                              "Resurrection offered",
		"You have gained a level! Welcome to level 12!":                      "LEVEL 12!",
		"Widdie says, 'a racnar has become ENRAGED. You have been summoned'": "",
	} {
		var got string
		e := NewEngine(func(ev Event) {
			if ev.Splash != nil {
				got += ev.Splash.Text
				seen[ev.Trigger] = true
			}
		})
		if err := e.Load(all, "Flow"); err != nil {
			t.Fatal(err)
		}
		e.Line(line, time.Now())
		if got != want {
			t.Errorf("%q shows %q, want %q", line, got, want)
		}
	}
	for _, tr := range all {
		if tr.Splash != nil && !seen[tr.ID] {
			t.Errorf("no line tests %q", tr.Name)
		}
	}
}

// TestStarterOnLog counts what fires on the log in EQLYTICS_TEST_LOG.
func TestStarterOnLog(t *testing.T) {
	log := os.Getenv("EQLYTICS_TEST_LOG")
	if log == "" {
		t.Skip("EQLYTICS_TEST_LOG is not set")
	}
	p, err := Starter()
	if err != nil {
		t.Fatal(err)
	}
	var on []*Trigger
	p.Folder.Walk(func(_ []*Folder, _ *Folder, t *Trigger) {
		if t != nil {
			on = append(on, t)
		}
	})
	count, example := map[string]int{}, map[string]string{}
	res, err := TestLog(context.Background(), on, log, func(_ time.Time, line string, events []Event) {
		for _, ev := range events {
			if line != "" {
				if count[ev.TriggerName]++; count[ev.TriggerName]%97 == 1 {
					example[ev.TriggerName] += "\n      " + line
				}
				break
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for n := range count {
		names = append(names, n)
	}
	sort.Strings(names)
	t.Logf("%d lines, %v per line, problems %v", res.Lines, res.PerLine, res.Problems)
	for _, n := range names {
		if len(example[n]) > 500 {
			example[n] = example[n][:500]
		}
		t.Logf("%6d %s%s", count[n], n, example[n])
	}
}
