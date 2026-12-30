// Command overlay-trial checks, on a player's own computer, the two things
// the desktop app plan depends on: that an overlay stays above EverQuest
// without taking clicks or focus, and how soon a log line can be shown.
//
//	overlay-trial [flags] eqlog_Char_server.txt
//
// It only reads the log and draws one window. The report has timings and the
// kind of desktop, no log text.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"golang.org/x/image/font"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/overlay"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

const (
	width, height = 900, 150
	barLength     = 30 * time.Second
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	managed := flag.Bool("managed", false, "Linux: let the window manager keep the overlay on top (try this if the normal way stays behind the game; some window managers then block clicks)")
	x := flag.Int("x", -1, "left edge in pixels (default: centered)")
	y := flag.Int("y", -1, "top edge in pixels (default: near the top)")
	runFor := flag.Duration("for", 0, "stop by itself after this long, e.g. 5m (default: until Ctrl-C)")
	report := flag.String("report", defaultReport(), "where to write the report")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: overlay-trial [flags] <eqlog_Character_server.txt>\nWithout a log file it only shows the timer bar.")
		flag.PrintDefaults()
	}
	flag.Parse()

	scr, err := overlay.Screen()
	if err != nil {
		return err
	}
	pos := image.Pt(scr.Min.X+(scr.Dx()-width)/2, scr.Min.Y+scr.Dy()/8)
	if *x >= 0 {
		pos.X = *x
	}
	if *y >= 0 {
		pos.Y = *y
	}
	win, err := overlay.New(overlay.Options{Bounds: image.Rectangle{Min: pos, Max: pos.Add(image.Pt(width, height))}, Managed: *managed})
	if err != nil {
		return err
	}
	defer win.Close()
	big, err := overlay.Face(30)
	if err != nil {
		return err
	}
	small, err := overlay.Face(18)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *runFor > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *runFor)
		defer cancel()
	}
	lines := make(chan []source.Line, 64)
	readErr := make(chan error, 1)
	path := flag.Arg(0)
	if path != "" {
		from, err := source.EndPosition(path)
		if errors.Is(err, os.ErrNotExist) {
			// Just archived: the game starts a new log with its next line.
			if arcs, _ := source.Archives(path); len(arcs) > 0 {
				err = nil
			}
		}
		if err != nil {
			return err
		}
		go func() {
			readErr <- source.Read(ctx, path, from, source.Options{Follow: true, Wait: true, Poll: 10 * time.Millisecond}, lines)
		}()
	}
	fmt.Println("The overlay is showing. Start EverQuest in windowed or borderless mode, then check:")
	fmt.Println("  1. The timer bar stays above the game, also after you click in the game.")
	fmt.Println("  2. Clicking on the bar clicks the game behind it.")
	fmt.Println("  3. The game keeps the keyboard.")
	fmt.Println("Play or fight for a few minutes, then press Ctrl-C here for the report.")

	var st stats
	start := time.Now()
	splash, splashEnd := "", time.Time{}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return finish(*report, *managed, scr, &st, win.Clicks(), time.Since(start), path != "")
		case err := <-readErr:
			if ctx.Err() == nil {
				return fmt.Errorf("reading the log: %w", err)
			}
		case batch := <-lines:
			seen := time.Now()
			for _, l := range batch {
				if ts, body, err := logline.Split(l.Text); err == nil {
					st.late = append(st.late, floating(seen).Sub(ts))
					splash, splashEnd = body, seen.Add(3*time.Second)
				}
			}
			if err := win.Draw(paint(big, small, start, splash)); err != nil {
				return err
			}
			st.draw = append(st.draw, time.Since(seen))
		case now := <-tick.C:
			if now.After(splashEnd) {
				splash = ""
			}
			if err := win.Draw(paint(big, small, start, splash)); err != nil {
				return err
			}
		}
	}
}

// defaultReport is next to the program, so it is easy to find when the log
// was dropped on the program instead of using a terminal.
func defaultReport() string {
	const name = "overlay-trial-report.txt"
	exe, err := os.Executable()
	if err != nil {
		return name
	}
	return filepath.Join(filepath.Dir(exe), name)
}

// floating is t's wall clock in UTC, as in log timestamps, with fractions.
func floating(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

func paint(big, small font.Face, start time.Time, splash string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	left := barLength - time.Since(start)%barLength
	overlay.Fill(img, image.Rect(0, 0, width, 44), color.RGBA{A: 150})
	c := color.RGBA{R: 30, G: 110, B: 190, A: 220}
	if left < 5*time.Second {
		c = color.RGBA{R: 200, G: 50, B: 30, A: 220}
	}
	overlay.Fill(img, image.Rect(3, 3, 3+int(float64(width-6)*left.Seconds()/barLength.Seconds()), 41), c)
	overlay.Text(img, small, 14, 28, "Eqlytics overlay trial", color.White)
	overlay.Text(img, small, width-64, 28, fmt.Sprintf("%.1f", left.Seconds()), color.White)
	if splash != "" {
		r := []rune(splash)
		for len(r) > 1 && font.MeasureString(big, string(r)).Ceil() > width-20 {
			r = r[:len(r)-1]
		}
		overlay.Text(img, big, 10, 96, string(r), color.RGBA{R: 255, G: 210, B: 60, A: 255})
	}
	return img
}

type stats struct {
	late []time.Duration // line read minus its timestamp (whole seconds)
	draw []time.Duration // line read until the window was updated
}

func pct(d []time.Duration, p int) time.Duration {
	s := append([]time.Duration(nil), d...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[min(len(s)-1, len(s)*p/100)].Round(100 * time.Microsecond)
}

func finish(path string, managed bool, scr image.Rectangle, st *stats, clicks int, ran time.Duration, hasLog bool) error {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	p("Eqlytics overlay trial")
	p("system: %s/%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "linux" {
		p("desktop: %s, session: %s, managed: %v", env("XDG_CURRENT_DESKTOP"), env("XDG_SESSION_TYPE"), managed)
	}
	p("main monitor: %dx%d at %d,%d", scr.Dx(), scr.Dy(), scr.Min.X, scr.Min.Y)
	p("ran for: %s", ran.Round(time.Second))
	p("clicks caught by the overlay: %d (should be 0)", clicks)
	switch {
	case !hasLog:
		p("log: none given")
	case len(st.late) == 0:
		p("log: no new lines (is /log on in the game?)")
	default:
		p("log lines seen: %d", len(st.late))
		p("read to drawn: %s typical, %s slowest 5%%", pct(st.draw, 50), pct(st.draw, 95))
		// Timestamps are cut to whole seconds, so a line written at once
		// looks 0 to 1 s late, 0.5 s on average. More than that is delay
		// added by the game.
		p("line age when read: %s least, %s typical, %s slowest 5%%", pct(st.late, 0), pct(st.late, 50), pct(st.late, 95))
		p("estimated delay added by the game: about %s (rough below 100 lines)", max(0, pct(st.late, 50)-500*time.Millisecond))
	}
	fmt.Print("\n", b.String())
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return err
	}
	fmt.Println("Saved to", path)
	return nil
}

func env(k string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return "unknown"
}
