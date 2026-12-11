// Package logline splits a raw EverQuest log line into its timestamp and body.
//
// Every well-formed line starts with a fixed-width 26-character prefix:
//
//	[Mon Feb 07 21:36:36 2022] Body text...
//
// The timestamp is local game-client time with second resolution and no zone.
// It is returned as a time.Time in UTC carrying the wall-clock value as
// written (a "floating" local time), so results do not depend on the zone of
// the machine that parses the log.
package logline

import (
	"errors"
	"strings"
	"time"
)

// Layout is the Go time layout of the bracketed timestamp.
const Layout = "Mon Jan 02 15:04:05 2006"

// prefixLen is len("[Mon Feb 07 21:36:36 2022] ").
const prefixLen = 1 + len(Layout) + 2

// ErrMalformed is returned for lines without a valid timestamp prefix.
var ErrMalformed = errors.New("logline: missing or invalid timestamp prefix")

// Split returns the timestamp and the body of a log line. A trailing CR/LF is
// removed. Lines without a valid prefix return ErrMalformed; callers should
// count and skip them rather than abort.
func Split(line string) (time.Time, string, error) {
	line = strings.TrimRight(line, "\r\n")
	if len(line) < prefixLen || line[0] != '[' || line[prefixLen-2] != ']' || line[prefixLen-1] != ' ' {
		return time.Time{}, "", ErrMalformed
	}
	ts, err := time.Parse(Layout, line[1:prefixLen-2])
	if err != nil {
		return time.Time{}, "", ErrMalformed
	}
	return ts, line[prefixLen:], nil
}
