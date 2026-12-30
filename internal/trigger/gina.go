package trigger

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

type ginaGroup struct {
	Name     string        `xml:"Name"`
	Comments string        `xml:"Comments"`
	Groups   []ginaGroup   `xml:"TriggerGroups>TriggerGroup"`
	Triggers []ginaTrigger `xml:"Triggers>Trigger"`
}

type ginaTrigger struct {
	Name        string `xml:"Name"`
	Text        string `xml:"TriggerText"`
	Comments    string `xml:"Comments"`
	EnableRegex string `xml:"EnableRegex"`
	ginaActions
	Clipboard     string       `xml:"CopyToClipboard"`
	TimerType     string       `xml:"TimerType"`
	TimerName     string       `xml:"TimerName"`
	ByName        string       `xml:"RestartBasedOnTimerName"`
	Millis        string       `xml:"TimerMillisecondDuration"`
	Seconds       string       `xml:"TimerDuration"`
	StartBehavior string       `xml:"TimerStartBehavior"`
	EndingTime    string       `xml:"TimerEndingTime"`
	UseEnding     string       `xml:"UseTimerEnding"`
	UseEnded      string       `xml:"UseTimerEnded"`
	Ending        *ginaActions `xml:"TimerEndingTrigger"`
	Ended         *ginaActions `xml:"TimerEndedTrigger"`
	Counter       string       `xml:"UseCounterResetTimer"`
	Enders        []struct {
		Text        string `xml:"EarlyEndText"`
		EnableRegex string `xml:"EnableRegex"`
	} `xml:"TimerEarlyEnders>EarlyEnder"`
}

type ginaActions struct {
	UseText   string `xml:"UseText"`
	Display   string `xml:"DisplayText"`
	UseVoice  string `xml:"UseTextToVoice"`
	Voice     string `xml:"TextToVoiceText"`
	Interrupt string `xml:"InterruptSpeech"`
	PlayMedia string `xml:"PlayMediaFile"`
	Media     string `xml:"MediaFileName"`
}

func yes(s string) bool { return strings.EqualFold(strings.TrimSpace(s), "true") }

// ginaOther are GINA tokens with no counterpart here.
var ginaOther = regexp.MustCompile(`(?i)\{(TS|COUNTER|L|LINE|[SN]\d*\s*[<>=][^}]*)\}`)

// parseGINA converts a GINA package's ShareData.xml. Ids are made from the
// place in the package, so importing a newer version updates the triggers.
func parseGINA(b []byte, name string) (*Pack, error) {
	var data struct {
		Groups []ginaGroup `xml:"TriggerGroups>TriggerGroup"`
	}
	dec := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(b, []byte("\ufeff"))))
	if err := dec.Decode(&data); err != nil {
		return nil, fmt.Errorf("the GINA package is damaged: %w", err)
	}
	if len(data.Groups) == 0 {
		return nil, errors.New("the GINA package holds no trigger groups")
	}
	p := &Pack{Format: Format, Sounds: map[string][]byte{}}
	seen := map[string]int{}
	id := func(where string) string {
		seen[where]++
		if n := seen[where]; n > 1 {
			where += "#" + strconv.Itoa(n)
		}
		return shortHash("gina:" + where)
	}
	var folder func(g ginaGroup, where string, depth int) *Folder
	folder = func(g ginaGroup, where string, depth int) *Folder {
		n := strings.TrimSpace(g.Name)
		if n == "" {
			n = "Unnamed"
		}
		where += "/" + n
		f := &Folder{ID: id(where), Name: n, Comment: g.Comments, On: true}
		if depth > maxDepth {
			return f // validate reports nesting; stop the recursion here
		}
		for _, t := range g.Triggers {
			c, notes := t.convert()
			c.ID = id(where + "//" + c.Name)
			for _, note := range notes {
				p.Notes = append(p.Notes, strings.TrimPrefix(where, "/")+"/"+c.Name+": "+note)
			}
			if err := c.Validate(); err != nil {
				p.Notes = append(p.Notes, strings.TrimPrefix(where, "/")+"/"+c.Name+": left out, "+err.Error())
				continue
			}
			f.Triggers = append(f.Triggers, c)
		}
		for _, s := range g.Groups {
			f.Folders = append(f.Folders, folder(s, where, depth+1))
		}
		return f
	}
	if len(data.Groups) == 1 {
		p.Folder = folder(data.Groups[0], "", 1)
	} else {
		p.Folder = &Folder{ID: id("package " + name), Name: name}
		for _, g := range data.Groups {
			p.Folder.Folders = append(p.Folder.Folders, folder(g, "", 1))
		}
	}
	if err := validate(&Folder{Folders: []*Folder{p.Folder}}); err != nil {
		return nil, fmt.Errorf("the GINA package cannot be used: %w", err)
	}
	return p, nil
}

func (g ginaTrigger) convert() (*Trigger, []string) {
	var notes []string
	t := &Trigger{Name: strings.TrimSpace(g.Name), Comment: g.Comments, On: true,
		Pattern: Pattern{Match: g.Text, Plain: !yes(g.EnableRegex)}}
	if t.Name == "" {
		t.Name = "Unnamed"
	}
	if yes(g.Clipboard) {
		notes = append(notes, "copying text to the clipboard is not supported")
	}
	if yes(g.Counter) {
		notes = append(notes, "counters are not supported")
	}
	t.Actions = g.ginaActions.convert(&notes)
	number := func(s string) float64 {
		f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return f
	}
	kind := map[string]string{"timer": Countdown, "repeatingtimer": Repeat, "stopwatch": Stopwatch}[strings.ToLower(g.TimerType)]
	switch {
	case kind != "":
		tm := &Timer{Name: g.TimerName, Kind: kind, Seconds: number(g.Seconds)}
		if ms := number(g.Millis); ms > 0 {
			tm.Seconds = ms / 1000
		}
		switch strings.ToLower(g.StartBehavior) {
		case "startnewtimer":
			tm.Again = Another
		case "ignoreifrunning":
			tm.Again = Ignore
		default:
			if tm.Again = RestartAll; yes(g.ByName) {
				tm.Again = Restart
			}
		}
		if kind == Stopwatch {
			tm.Seconds = 0
		} else if tm.Seconds == 0 {
			notes = append(notes, "its timer has no duration and is left out")
			tm = nil
		}
		if tm == nil {
			break
		}
		if yes(g.UseEnding) && g.Ending != nil {
			a := g.Ending.convert(&notes)
			tm.WarnAt, tm.Warn = number(g.EndingTime), &a
		}
		if yes(g.UseEnded) && g.Ended != nil {
			a := g.Ended.convert(&notes)
			tm.End = &a
		}
		for _, e := range g.Enders {
			if e.Text != "" {
				tm.EndEarly = append(tm.EndEarly, Pattern{Match: e.Text, Plain: !yes(e.EnableRegex)})
			}
		}
		t.Timer = tm
	case g.TimerType != "" && !strings.EqualFold(g.TimerType, "NoTimer"):
		notes = append(notes, fmt.Sprintf("unknown timer type %q", g.TimerType))
	}
	texts := g.Text + g.TimerName + g.Display + g.Voice
	for _, m := range ginaOther.FindAllString(texts, -1) {
		notes = append(notes, m+" is not supported and stays as written")
	}
	return t, notes
}

func (g ginaActions) convert(notes *[]string) Actions {
	var a Actions
	if yes(g.UseText) && g.Display != "" {
		a.Splash = &Splash{Text: g.Display}
	}
	if yes(g.UseVoice) && g.Voice != "" {
		a.Speech = &Speech{Text: g.Voice, Interrupt: yes(g.Interrupt)}
	}
	if yes(g.PlayMedia) {
		// Packages name the file on the author's disk but do not hold it.
		file := path.Base(strings.ReplaceAll(g.Media, `\`, "/"))
		a.Sound = &Sound{Name: Sounds[0]}
		*notes = append(*notes, fmt.Sprintf("its sound file %q is not in the package; it plays %q instead", file, Sounds[0]))
	}
	return a
}
