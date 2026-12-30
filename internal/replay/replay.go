// Package replay copies an old log into a new file line by line at the pace
// the lines were written (or faster), so the live view can be developed and
// demonstrated without playing. The copy is followed like a real log, and a
// Clock stands in for the game's "now".
package replay

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// MaxGap is the longest quiet stretch (in log time) a replay waits through;
// longer gaps, such as between play sessions, are skipped.
const MaxGap = 60 * time.Second

// Clock is the replay's log time: base plus wall time since then, times
// Speed. It is safe for concurrent use.
type Clock struct {
	Speed float64

	mu   sync.Mutex
	base time.Time // log time at wallAt
	at   time.Time // wall time of base
	wall func() time.Time
}

// NewClock returns a clock at log time base running speed times real time.
func NewClock(base time.Time, speed float64) *Clock {
	if speed <= 0 {
		speed = 1
	}
	c := &Clock{Speed: speed, wall: time.Now}
	c.base, c.at = base, c.wall()
	return c
}

// Now returns the current log time.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nowLocked()
}

func (c *Clock) nowLocked() time.Time {
	return c.base.Add(time.Duration(float64(c.wall().Sub(c.at)) * c.Speed))
}

// jump moves the clock forward to t (skipping a long gap).
func (c *Clock) jump(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t.After(c.nowLocked()) {
		c.base, c.at = t, c.wall()
	}
}

// wait returns how long until the clock reaches t (0 if it has).
func (c *Clock) wait(t time.Time) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := t.Sub(c.nowLocked())
	if d <= 0 {
		return 0
	}
	return time.Duration(float64(d) / c.Speed)
}

// FirstTime returns the timestamp of the first line of src that has one.
func FirstTime(src string) (time.Time, error) {
	f, err := source.Open(src)
	if err != nil {
		return time.Time{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if ts, _, err := logline.Split(sc.Text()); err == nil {
			return ts, nil
		}
	}
	if err := sc.Err(); err != nil {
		return time.Time{}, err
	}
	return time.Time{}, errors.New("no timestamped lines in " + src)
}

// Run appends the lines of src to dst as the clock reaches each line's
// timestamp, until src ends or ctx is done. Lines without a timestamp go
// out with the line before them. Each line is written whole, so a reader
// never sees a partial line.
func Run(ctx context.Context, src, dst string, clock *Clock) error {
	in, err := source.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	r := bufio.NewReaderSize(in, 64<<10)
	var pending []byte // lines due now, written in one go before sleeping
	flush := func() error {
		if len(pending) == 0 {
			return nil
		}
		_, err := out.Write(pending)
		pending = pending[:0]
		return err
	}
	var last time.Time
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			if line[len(line)-1] != '\n' {
				line = append(line, '\n')
			}
			if ts, _, perr := logline.Split(string(line)); perr == nil {
				if !last.IsZero() && ts.Sub(last) > MaxGap {
					clock.jump(ts.Add(-time.Second))
				}
				last = ts
				if d := clock.wait(ts); d > 0 {
					if err := flush(); err != nil {
						return err
					}
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(d):
					}
				}
			}
			pending = append(pending, line...)
			if len(pending) > 256<<10 {
				if err := flush(); err != nil {
					return err
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return flush()
		}
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}
