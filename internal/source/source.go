// Package source reads EverQuest log files, either once to the end or
// following new lines as the game writes them.
package source

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Position is where reading stopped: the byte offset just after the last
// complete line and that line's 1-based number. The zero value is the start
// of the file.
type Position struct {
	Offset int64 `json:"offset"`
	LineNo int64 `json:"line_no"`
}

// Line is one complete log line without its line terminator.
type Line struct {
	No   int64 // 1-based line number in the current file
	End  int64 // byte offset just after this line (resume point)
	Text string
	// Reset is set on the first line after the file was truncated or replaced:
	// line numbers restart at 1 and the log identity may have changed.
	Reset bool
}

// Options control following.
type Options struct {
	Follow bool          // keep waiting for new lines at EOF
	Poll   time.Duration // how often to check for growth while following (default 250ms)
	// IdleMarkers makes a following reader send an empty batch each time a
	// poll finds no new data, i.e. it has caught up with the game. The marker
	// is ordered with the lines, so a consumer that sees it has seen every
	// line written so far.
	IdleMarkers bool
}

// Read sends the lines of path, starting at from, to out in batches. Without
// Follow it returns at end of file (a final line without newline is
// included). With Follow it returns only when ctx is done; it then handles a
// file that shrinks (truncated: restart at 0) or is replaced by a new file
// at the same path (rotated: drain the old one, then start the new one at 0).
func Read(ctx context.Context, path string, from Position, opt Options, out chan<- []Line) error {
	if opt.Poll <= 0 {
		opt.Poll = 250 * time.Millisecond
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	pos := from
	reset := false
	if pos.Offset > fi.Size() {
		pos, reset = Position{}, true // file is shorter than the saved position
	}
	if _, err := f.Seek(pos.Offset, io.SeekStart); err != nil {
		return err
	}
	r := bufio.NewReaderSize(f, 256*1024)

	const batchSize = 1024
	batch := make([]Line, 0, batchSize)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		select {
		case out <- batch:
		case <-ctx.Done():
			return ctx.Err()
		}
		batch = make([]Line, 0, batchSize)
		return nil
	}
	var partial []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			partial = append(partial, chunk...)
			continue
		}
		if len(chunk) > 0 && err == nil {
			var text []byte
			if len(partial) > 0 {
				text = append(partial, chunk...)
				partial = nil
			} else {
				text = chunk
			}
			pos.Offset += int64(len(text))
			pos.LineNo++
			batch = append(batch, Line{No: pos.LineNo, End: pos.Offset, Text: trimEOL(text), Reset: reset})
			reset = false
			if len(batch) == batchSize {
				if err := flush(); err != nil {
					return err
				}
			}
			continue
		}
		if err != io.EOF {
			return err
		}
		// EOF: chunk holds an incomplete line (if any).
		partial = append(partial, chunk...)
		if !opt.Follow {
			if len(partial) > 0 {
				pos.Offset += int64(len(partial))
				pos.LineNo++
				batch = append(batch, Line{No: pos.LineNo, End: pos.Offset, Text: trimEOL(partial), Reset: reset})
			}
			return flush()
		}
		if err := flush(); err != nil {
			return err
		}
		if opt.IdleMarkers {
			select {
			case out <- []Line{}:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(opt.Poll):
		}
		// Detect truncation and rotation. A partial line is kept and
		// completed by the next read; its bytes are not yet in pos.
		cur, err := f.Stat()
		if err != nil {
			return err
		}
		if cur.Size() < pos.Offset+int64(len(partial)) {
			// Truncated in place: start over.
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return err
			}
			r.Reset(f)
			pos, partial, reset = Position{}, nil, true
			continue
		}
		if cur.Size() > pos.Offset+int64(len(partial)) {
			continue // grew: read on
		}
		if nfi, err := os.Stat(path); err == nil && !os.SameFile(cur, nfi) {
			// Replaced: the old handle is drained (we are at its EOF).
			nf, err := os.Open(path)
			if err != nil {
				continue // may be mid-rename; retry next poll
			}
			f.Close()
			f = nf
			r.Reset(f)
			pos, partial, reset = Position{}, nil, true
		}
	}
}

func trimEOL(b []byte) string {
	b = bytes.TrimSuffix(b, []byte("\n"))
	b = bytes.TrimSuffix(b, []byte("\r"))
	return string(b)
}

// EndPosition returns the position at the current end of the file, counting
// complete lines so line numbers stay correct when following from the end.
func EndPosition(path string) (Position, error) {
	f, err := os.Open(path)
	if err != nil {
		return Position{}, err
	}
	defer f.Close()
	var pos Position
	buf := make([]byte, 1024*1024)
	for {
		n, err := f.Read(buf)
		for _, c := range buf[:n] {
			pos.Offset++
			if c == '\n' {
				pos.LineNo++
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return Position{}, err
		}
	}
	// Stop after the last complete line; a trailing partial line is read later.
	if tail := tailWithoutNewline(path, pos.Offset); tail > 0 {
		pos.Offset -= tail
	}
	return pos, nil
}

func tailWithoutNewline(path string, size int64) int64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	const max = 64 * 1024
	start := size - max
	if start < 0 {
		start = 0
	}
	buf := make([]byte, size-start)
	if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
		return 0
	}
	i := bytes.LastIndexByte(buf, '\n')
	return int64(len(buf) - 1 - i)
}

// LogID identifies one log file across runs: a hash of the file name and its
// first line, so it is stable while the game appends and changes when the
// file is truncated or replaced. An empty file has an ID based on the name.
func LogID(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	first, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return logID(filepath.Base(path), strings.TrimRight(first, "\r\n")), nil
}

func logID(base, firstLine string) string {
	h := sha1.Sum([]byte(strings.ToLower(base) + "\n" + firstLine))
	return hex.EncodeToString(h[:8])
}

var fileNameRe = regexp.MustCompile(`(?i)^eqlog_([A-Za-z]+)_([A-Za-z0-9]+)`)

// CharacterServer extracts the character and server from a log file name
// such as eqlog_Anamorf_aradune.txt or eqlog_Anamorf_aradune_20230827_202046.txt.
func CharacterServer(path string) (character, server string, ok bool) {
	m := fileNameRe.FindStringSubmatch(filepath.Base(path))
	if m == nil {
		return "", "", false
	}
	return m[1], strings.ToLower(m[2]), true
}
