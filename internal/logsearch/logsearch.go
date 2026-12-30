// Package logsearch finds text in a log and in its archives by reading the
// raw text; there is no index. Reading a 500 MB log with a few workers takes
// a fraction of a second once the file is in the OS cache, about as fast as a
// Parquet copy, and it is never out of date.
//
// Archives are the files <log dir>/archive/<log name>.archived-<yyyymmdd>-<hhmmss>.txt,
// or the same name plus .zst; "-2" and so on follows the time when two were made
// in one second. A .zst archive is a series of independent zstd
// frames of a few MiB, each ending at a line end and giving its content size,
// so frames can be read in parallel and in any order.
package logsearch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/logline"
)

const (
	// chunkSize is how much of a plain log one worker reads at a time.
	chunkSize = 4 << 20
	// maxWorkers (and never more than half the cores) keeps a search from taking every core from the game.
	maxWorkers = 4
	// MaxLimit is the most matches one search returns.
	MaxLimit = 20000
	// MaxContext is the most lines Context returns on each side.
	MaxContext = 200
)

// ErrEmptyQuery is returned for a query without any words.
var ErrEmptyQuery = errors.New("type something to search for")

// ErrNotFound is returned for a file or offset that does not exist (any more).
var ErrNotFound = errors.New("that line is no longer in the log")

// Line is one log line. File and Offset address it for Context.
type Line struct {
	File   string    `json:"file"`        // file name, without folder
	Offset int64     `json:"offset"`      // of the line in the uncompressed text
	Time   time.Time `json:"ts,omitzero"` // zero when the line has no timestamp
	Text   string    `json:"text"`        // without the timestamp
}

// Result is what Search found.
type Result struct {
	Terms   []string `json:"terms"`
	Total   int      `json:"total"`   // every matching line
	Matches []Line   `json:"matches"` // the newest ones, newest first
	Files   int      `json:"files"`
	Bytes   int64    `json:"bytes"` // text searched, uncompressed
	Millis  int64    `json:"ms"`
}

// Terms splits a query into lower-case terms: words, and phrases in double
// quotes. A line matches when it contains all of them, in any order.
func Terms(query string) []string {
	var out []string
	for i, part := range strings.Split(query, `"`) {
		part = string(lower(nil, []byte(part)))
		words := strings.Fields(part)
		if i%2 == 1 { // inside quotes
			words = []string{part}
		}
		for _, w := range words {
			if strings.TrimSpace(w) != "" && !slices.Contains(out, w) {
				out = append(out, w)
			}
		}
	}
	return out
}

var archiveSuffix = regexp.MustCompile(`(?i)^(\.archived-\d{8}-\d{6}(-\d+)?)(\.[^.]+)?(\.zst)?$`)

// Files lists the archives of a log, oldest first, and then the log itself.
func Files(logPath string) ([]string, error) {
	base := filepath.Base(logPath)
	stem := base
	if strings.EqualFold(filepath.Ext(base), ".txt") {
		stem = base[:len(base)-4]
	}
	dir := filepath.Join(filepath.Dir(logPath), "archive")
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	names := map[string]string{} // time part -> file name
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || len(n) <= len(stem) || !strings.EqualFold(n[:len(stem)], stem) {
			continue
		}
		m := archiveSuffix.FindStringSubmatch(n[len(stem):])
		if m == nil {
			continue
		}
		// While an archive is being compressed both files exist: read one.
		key := strings.ToLower(m[1])
		if _, ok := names[key]; !ok || isZstd(n) {
			names[key] = n
		}
	}
	keys := make([]string, 0, len(names))
	for k := range names {
		keys = append(keys, k)
	}
	slices.Sort(keys) // the time in the name sorts oldest first
	var out []string
	for _, k := range keys {
		out = append(out, filepath.Join(dir, names[k]))
	}
	// Right after archiving there is no live log until the game writes again.
	if _, err := os.Stat(logPath); errors.Is(err, os.ErrNotExist) && len(out) > 0 {
		return out, nil
	}
	return append(out, logPath), nil
}

func isZstd(name string) bool { return strings.EqualFold(filepath.Ext(name), ".zst") }

// chunk is a run of whole lines that can be read on its own.
type chunk struct {
	file string
	base int64 // offset of the chunk's text in the file's text
	size int64
	// read returns the chunk's text and the offset of its first byte. It may
	// use buf's memory.
	read func(buf []byte) (text []byte, off int64, err error)
}

// open splits a file into chunks. close must be called when done with them.
func open(path string) (chunks []chunk, close func() error, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	if isZstd(path) {
		chunks, err = zstdChunks(f)
	} else {
		chunks, err = plainChunks(f)
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	for i := range chunks {
		chunks[i].file = filepath.Base(path)
	}
	return chunks, f.Close, nil
}

// Search reads the files (oldest first, as Files lists them) and returns the
// newest limit lines that match, and how many match in all.
func Search(ctx context.Context, files []string, query string, limit int) (*Result, error) {
	start := time.Now()
	terms := Terms(query)
	if len(terms) == 0 {
		return nil, ErrEmptyQuery
	}
	limit = min(max(limit, 1), MaxLimit)
	res := &Result{Terms: terms, Matches: []Line{}, Files: len(files)}

	var chunks []chunk
	for _, p := range files {
		cs, closeFile, err := open(p)
		if errors.Is(err, os.ErrNotExist) && len(files) > 1 {
			// Archived or compressed since it was listed; do not lose the
			// lines silently.
			return nil, errors.New("the log was being archived; search again")
		}
		if err != nil {
			return nil, err
		}
		defer closeFile()
		chunks = append(chunks, cs...)
	}
	slices.Reverse(chunks) // newest first
	for _, c := range chunks {
		res.Bytes += c.size
	}

	pats := make([][]byte, len(terms))
	for i, t := range terms {
		pats[i] = []byte(t)
	}
	// The longest term is likely the rarest: look for it first.
	slices.SortStableFunc(pats, func(a, b []byte) int { return len(b) - len(a) })

	var (
		mu     sync.Mutex
		next   int
		failed error
		wg     sync.WaitGroup
		counts = make([]int, len(chunks))
		found  = make([][]Line, len(chunks)) // newest first
	)
	for range min(maxWorkers, max(1, runtime.NumCPU()/2)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var buf, low []byte
			for {
				mu.Lock()
				i := next
				next++
				stop := failed != nil || i >= len(chunks)
				// Keep the text of as many matches as could still make the
				// newest limit, given the newer chunks that are done.
				want := limit
				for _, n := range counts[:min(i, len(counts))] {
					want -= n
				}
				mu.Unlock()
				if stop {
					return
				}
				err := ctx.Err()
				if err == nil {
					var text []byte
					var off int64
					if text, off, err = chunks[i].read(buf); err == nil {
						low = lower(low[:0], text)
						lines, n := scan(chunks[i].file, text, low, off, pats, want)
						mu.Lock()
						found[i], counts[i] = lines, n
						mu.Unlock()
						buf = text
					}
				}
				if err != nil {
					mu.Lock()
					failed = errors.Join(failed, err)
					mu.Unlock()
					return
				}
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if failed != nil {
		return nil, failed
	}
	for i, n := range counts {
		res.Total += n
		room := limit - len(res.Matches)
		res.Matches = append(res.Matches, found[i][:min(room, len(found[i]))]...)
	}
	res.Millis = time.Since(start).Milliseconds()
	return res, nil
}

// scan returns the last want matching lines of text, last first, and the
// number of matching lines. low is text in lower case.
func scan(file string, text, low []byte, off int64, pats [][]byte, want int) ([]Line, int) {
	type span struct{ from, to int }
	var last []span // ring of the last want matches
	n := 0
next:
	for pos := 0; pos < len(low); {
		i := bytes.Index(low[pos:], pats[0])
		if i < 0 {
			break
		}
		i += pos
		from := bytes.LastIndexByte(low[pos:i], '\n') + 1 + pos
		to := len(low)
		if j := bytes.IndexByte(low[i:], '\n'); j >= 0 {
			to = i + j
		}
		pos = to + 1
		for _, p := range pats[1:] {
			if !bytes.Contains(low[from:to], p) {
				continue next
			}
		}
		if want > 0 {
			if len(last) < want {
				last = append(last, span{from, to})
			} else {
				last[n%want] = span{from, to}
			}
		}
		n++
	}
	out := make([]Line, 0, len(last))
	for k := range last {
		s := last[(n-1-k)%len(last)]
		out = append(out, makeLine(file, off+int64(s.from), text[s.from:s.to]))
	}
	return out, n
}

func makeLine(file string, off int64, raw []byte) Line {
	l := Line{File: file, Offset: off}
	ts, body, err := logline.Split(string(raw))
	if err != nil {
		l.Text = strings.TrimRight(string(raw), "\r\n")
		return l
	}
	l.Time, l.Text = ts, body
	return l
}

var lowerTable = func() (t [256]byte) {
	for i := range t {
		t[i] = byte(i)
		if 'A' <= i && i <= 'Z' {
			t[i] += 'a' - 'A'
		}
	}
	return
}()

// lower appends src to dst with ASCII letters in lower case. Unlike
// bytes.ToLower it never changes the length, so offsets stay the same.
func lower(dst, src []byte) []byte {
	dst = slices.Grow(dst, len(src))[:len(src)]
	for i, c := range src {
		dst[i] = lowerTable[c]
	}
	return dst
}

// Context returns the line at offset in one of the files, with up to n lines
// before and after it, oldest first, and the line's index among them. It does
// not cross from one file into the next.
func Context(files []string, name string, offset int64, n int) ([]Line, int, error) {
	n = min(max(n, 0), MaxContext)
	i := slices.IndexFunc(files, func(p string) bool { return filepath.Base(p) == name })
	if i < 0 {
		return nil, 0, ErrNotFound
	}
	chunks, closeFile, err := open(files[i])
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			err = ErrNotFound
		}
		return nil, 0, err
	}
	defer closeFile()

	read := func(c int) ([]Line, error) {
		text, off, err := chunks[c].read(nil)
		if err != nil {
			return nil, err
		}
		var out []Line
		for len(text) > 0 {
			end := len(text)
			if j := bytes.IndexByte(text, '\n'); j >= 0 {
				end = j + 1
			}
			out = append(out, makeLine(name, off, text[:end]))
			off += int64(end)
			text = text[end:]
		}
		return out, nil
	}
	c := slices.IndexFunc(chunks, func(c chunk) bool { return offset >= c.base && offset < c.base+c.size })
	if c < 0 {
		return nil, 0, ErrNotFound
	}
	lines, err := read(c)
	if err != nil {
		return nil, 0, err
	}
	at := slices.IndexFunc(lines, func(l Line) bool { return l.Offset == offset })
	if at < 0 {
		return nil, 0, ErrNotFound
	}
	// Neighbouring chunks can be empty, when a line is longer than a chunk.
	for i := c - 1; i >= 0 && at < n; i-- {
		before, err := read(i)
		if err != nil {
			return nil, 0, err
		}
		at += len(before)
		lines = append(before, lines...)
	}
	for i := c + 1; i < len(chunks) && len(lines)-1-at < n; i++ {
		after, err := read(i)
		if err != nil {
			return nil, 0, err
		}
		lines = append(lines, after...)
	}
	from, to := max(0, at-n), min(len(lines), at+n+1)
	return lines[from:to], at - from, nil
}
