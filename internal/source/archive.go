package source

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Archiving keeps the game's log small without losing a line. The log is
// renamed into an "archive" folder next to it, never copied and truncated:
// lines the game writes between a copy and a truncation would be gone. The
// game then starts a new log at the old path. Once no program has the
// renamed file open for writing it is compressed.
//
//	Logs/eqlog_Bob_xegony.txt
//	Logs/archive/eqlog_Bob_xegony.archived-20261230-153212.txt      just moved
//	Logs/archive/eqlog_Bob_xegony.archived-20261230-153212.txt.zst  compressed
//
// The content is the untouched log text, and the log id comes from the
// original file name, so an archive keeps its log id and line numbers.

// ArchiveDirName is the folder archives go to, next to the log.
const ArchiveDirName = "archive"

const zstExt = ".zst"

const archiveStamp = "20060102-150405"

var archiveRe = regexp.MustCompile(`^(.+)\.archived-(\d{8}-\d{6})(?:-\d+)?(\.[^.]+)?(\.zst)?$`)

// ErrInUse means another program has the file open for writing.
var ErrInUse = errors.New("the file is open for writing in another program")

// Archive is one archived log.
type Archive struct {
	Path       string    `json:"path"`
	Size       int64     `json:"size"`      // of the log text
	DiskSize   int64     `json:"disk_size"` // of the file
	Compressed bool      `json:"compressed"`
	ArchivedAt time.Time `json:"archived_at"`
}

// OriginalName is the file name a log had before it was archived; for any
// other file, its own name.
func OriginalName(path string) string {
	base := filepath.Base(path)
	if m := archiveRe.FindStringSubmatch(base); m != nil {
		return m[1] + m[3]
	}
	return strings.TrimSuffix(base, zstExt)
}

func compressed(path string) bool { return strings.HasSuffix(path, zstExt) }

type zstReader struct {
	*zstd.Decoder
	f *os.File
}

func (z zstReader) Close() error {
	z.Decoder.Close()
	return z.f.Close()
}

// Open reads a log's text, whether it is a plain log or a compressed archive.
func Open(path string) (io.ReadCloser, error) {
	f, err := openLog(path)
	if err != nil || !compressed(path) {
		return f, err
	}
	d, err := zstd.NewReader(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return zstReader{d, f}, nil
}

// Size is the length of a log's text, normally without decompressing an archive.
func Size(path string) (int64, error) {
	f, err := openLog(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if !compressed(path) {
		fi, err := f.Stat()
		if err != nil {
			return 0, err
		}
		return fi.Size(), nil
	}
	size, err := framesSize(f)
	if errors.Is(err, errNoSize) {
		// A tiny frame, or compressed by another tool: count.
		r, err := Open(path)
		if err != nil {
			return 0, err
		}
		defer r.Close()
		return io.Copy(io.Discard, r)
	}
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	return size, nil
}

var errNoSize = errors.New("a zstd frame does not state its size")

// framesSize adds up the content sizes in the frame headers, stepping over
// the compressed blocks.
func framesSize(f io.ReaderAt) (int64, error) {
	var off, total int64
	buf := make([]byte, zstd.HeaderMaxSize)
	for {
		n, err := f.ReadAt(buf, off)
		if n == 0 && err == io.EOF {
			return total, nil
		}
		if err != nil && err != io.EOF {
			return 0, err
		}
		var h zstd.Header
		if err := h.Decode(buf[:n]); err != nil {
			return 0, err
		}
		if h.Skippable || !h.HasFCS {
			return 0, errNoSize
		}
		total += int64(h.FrameContentSize)
		off += int64(h.HeaderSize)
		for last := false; !last; {
			var b [3]byte
			if _, err := f.ReadAt(b[:], off); err != nil {
				return 0, err
			}
			v := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
			last = v&1 != 0
			n := int64(v >> 3)
			if v>>1&3 == 1 { // one byte, repeated
				n = 1
			}
			off += 3 + n
		}
		if h.HasCheckSum {
			off += 4
		}
	}
}

// Archives lists the archives of a log, oldest first. Unreadable files are
// left out.
func Archives(logPath string) ([]Archive, error) {
	dir := filepath.Join(filepath.Dir(logPath), ArchiveDirName)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = true
	}
	var out []Archive
	for _, e := range entries {
		m := archiveRe.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() || !strings.EqualFold(m[1]+m[3], filepath.Base(logPath)) {
			continue
		}
		// Stopped between compressing and deleting: the plain file counts,
		// and is compressed again.
		if m[4] != "" && names[strings.TrimSuffix(e.Name(), zstExt)] {
			continue
		}
		p := filepath.Join(dir, e.Name())
		size, err := Size(p)
		if err != nil {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		at, _ := time.ParseInLocation(archiveStamp, m[2], time.Local)
		out = append(out, Archive{Path: p, Size: size, DiskSize: fi.Size(), Compressed: m[4] != "", ArchivedAt: at})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.ArchivedAt.Equal(b.ArchivedAt) {
			return a.ArchivedAt.Before(b.ArchivedAt)
		}
		// The same second: by counter, which the first one lacks.
		pa, pb := strings.TrimSuffix(a.Path, zstExt), strings.TrimSuffix(b.Path, zstExt)
		if len(pa) != len(pb) {
			return len(pa) < len(pb)
		}
		return pa < pb
	})
	return out, nil
}

// MoveToArchive renames the log into its archive folder and returns the new
// path. When another program denies that, nothing has changed. A program
// that still has the log open keeps writing to the renamed file.
//
// On Windows, a program that tries to open the log during the rename itself
// (well under a millisecond) is refused, so callers pick a quiet moment.
func MoveToArchive(logPath string, now time.Time) (string, error) {
	fi, err := os.Stat(logPath)
	if err != nil {
		return "", err
	}
	if fi.IsDir() || compressed(logPath) || archiveRe.MatchString(filepath.Base(logPath)) {
		return "", fmt.Errorf("not a log that can be archived: %s", logPath)
	}
	if fi.Size() == 0 {
		return "", errors.New("the log is empty, so there is nothing to archive")
	}
	dir := filepath.Join(filepath.Dir(logPath), ArchiveDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Base(logPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext) + ".archived-" + now.Format(archiveStamp)
	exists := func(p string) bool { _, err := os.Lstat(p); return err == nil }
	dst := filepath.Join(dir, stem+ext)
	for i := 2; exists(dst) || exists(dst+zstExt); i++ {
		dst = filepath.Join(dir, stem+"-"+strconv.Itoa(i)+ext)
	}
	// A virus scanner or a search may have the log open for a moment.
	for try := 0; ; try++ {
		if err = os.Rename(logPath, dst); err == nil || try == 30 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		return "", fmt.Errorf("could not move the log, probably because another program has it open: %w", err)
	}
	return dst, nil
}

// HasWriter reports whether a program has the file open for writing.
func HasWriter(path string) bool {
	f, err := openNoWriter(path)
	if err != nil {
		return errors.Is(err, ErrInUse)
	}
	f.Close()
	return false
}

// CompressArchive replaces a plain archive with a compressed one. It returns
// ErrInUse, having changed nothing, while a program can still write to the
// file, and deletes the plain file only after reading the compressed one
// back and comparing it.
func CompressArchive(path string) (string, error) {
	if compressed(path) {
		return path, nil
	}
	in, err := openNoWriter(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	before, err := in.Stat()
	if err != nil {
		return "", err
	}
	dst := path + zstExt
	tmp := dst + ".tmp"
	defer os.Remove(tmp) // gone already on success
	sum, err := compressTo(tmp, in)
	if err != nil {
		return "", err
	}
	if err := verify(tmp, sum); err != nil {
		return "", err
	}
	after, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) || HasWriter(path) {
		return "", ErrInUse
	}
	os.Chtimes(tmp, time.Time{}, before.ModTime())
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	in.Close()
	return dst, os.Remove(path)
}

// frameSize is how much log text goes into one zstd frame.
const frameSize = 4 << 20

// compressTo writes in as independent zstd frames that each hold whole
// lines and state their size, so a search can decompress them in parallel.
// It returns the checksum of the text.
func compressTo(path string, in io.Reader) ([]byte, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// One core only: the game is probably running.
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		return nil, err
	}
	defer enc.Close()
	h := sha256.New()
	r := bufio.NewReaderSize(in, 256<<10)
	text := make([]byte, frameSize)
	var out []byte
	for eof := false; !eof; {
		n, err := io.ReadFull(r, text[:frameSize])
		frame := text[:n]
		if err == nil { // full: go on to the end of the line
			var rest []byte
			rest, err = r.ReadBytes('\n')
			frame = append(frame, rest...)
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			eof = true
		} else if err != nil {
			return nil, err
		}
		if len(frame) == 0 {
			break
		}
		h.Write(frame)
		out = enc.EncodeAll(frame, out[:0])
		if _, err := f.Write(out); err != nil {
			return nil, err
		}
	}
	if err := f.Sync(); err != nil {
		return nil, err
	}
	return h.Sum(nil), f.Close()
}

func verify(path string, want []byte) error {
	f, err := openLog(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d, err := zstd.NewReader(bufio.NewReaderSize(f, 1<<20))
	if err != nil {
		return err
	}
	defer d.Close()
	h := sha256.New()
	if _, err := io.Copy(h, d); err != nil {
		return err
	}
	if !bytes.Equal(h.Sum(nil), want) {
		return errors.New("the compressed archive does not match the log; kept the plain file")
	}
	return nil
}
