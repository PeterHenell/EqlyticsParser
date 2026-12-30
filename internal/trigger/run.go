package trigger

import (
	"context"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

// Poll is how often the log is checked for new lines. It costs under 2% of a
// processor core and keeps the wait for a line at 5 ms on average.
const Poll = 10 * time.Millisecond

// Run feeds the engine the lines written to a log from now on (from pos) and
// runs its timers until ctx is done. It keeps following when the log is
// archived. It reads the file on its own, apart from the parser, so saving
// fights never delays a trigger.
func (e *Engine) Run(ctx context.Context, path string, pos source.Position) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	lines := make(chan []source.Line, 16)
	read := make(chan error, 1)
	go func() {
		read <- source.Read(ctx, path, pos, source.Options{Follow: true, Wait: true, Poll: Poll}, lines)
	}()
	alarm := time.NewTimer(time.Hour)
	defer alarm.Stop()
	for {
		wait := time.Second // a Load can bring no timer forward, but be safe
		if next := e.Tick(time.Now()); !next.IsZero() {
			wait = min(wait, max(0, time.Until(next)))
		}
		alarm.Reset(wait)
		select {
		case batch := <-lines:
			now := time.Now()
			for _, l := range batch {
				if _, body, err := logline.Split(l.Text); err == nil {
					e.Line(body, now)
				}
			}
		case err := <-read:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		case <-alarm.C:
		}
	}
}
