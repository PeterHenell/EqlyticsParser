package logsearch

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/klauspost/compress/zstd"
)

// plainChunks splits a text file into fixed ranges. A chunk holds the lines
// that start in its range.
func plainChunks(f *os.File) ([]chunk, error) {
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := fi.Size() // lines the game adds from now on are not searched
	var out []chunk
	for base := int64(0); base < size; base += chunkSize {
		out = append(out, chunk{base: base, size: min(chunkSize, size-base), read: func(buf []byte) ([]byte, int64, error) {
			return readLines(f, buf, base, min(base+chunkSize, size), size)
		}})
	}
	return out, nil
}

// readLines returns the lines of r that start in [from, to), and where the
// first one starts. size is the end of the text.
func readLines(r io.ReaderAt, buf []byte, from, to, size int64) ([]byte, int64, error) {
	start := max(from-1, 0) // one byte early, to see if a line starts at from
	buf, err := readRange(r, buf[:0], start, to)
	if err != nil {
		return nil, 0, err
	}
	// Finish the last line.
	for end := to; end < size && len(buf) > 0 && buf[len(buf)-1] != '\n'; {
		n := len(buf)
		to := min(end+16<<10, size)
		if buf, err = readRange(r, buf, end, to); err != nil {
			return nil, 0, err
		}
		end = to
		if i := bytes.IndexByte(buf[n:], '\n'); i >= 0 {
			buf = buf[:n+i+1]
		}
	}
	if from == 0 {
		return buf, 0, nil
	}
	i := bytes.IndexByte(buf, '\n')
	// No line end, or only after the range: no line starts here.
	if i < 0 || start+int64(i)+1 >= to {
		return nil, to, nil
	}
	return buf[i+1:], start + int64(i) + 1, nil
}

// readRange appends bytes [from, to) of r to buf. A file cut short while
// reading gives what there is.
func readRange(r io.ReaderAt, buf []byte, from, to int64) ([]byte, error) {
	n := len(buf)
	buf = slices.Grow(buf, int(to-from))[:n+int(to-from)]
	m, err := r.ReadAt(buf[n:], from)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:n+m], nil
}

// maxFrame is the largest frame accepted, so a damaged or foreign file cannot
// use up the memory.
const maxFrame = 64 << 20

// zstdChunks finds the frames of a .zst archive without decompressing them.
func zstdChunks(f *os.File) ([]chunk, error) {
	data, err := io.ReadAll(f) // about a tenth of the text
	if err != nil {
		return nil, err
	}
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(maxWorkers), zstd.WithDecoderMaxMemory(maxFrame))
	if err != nil {
		return nil, err
	}
	bad := func(why string) ([]chunk, error) { return nil, fmt.Errorf("archive %s: %s", f.Name(), why) }
	var out []chunk
	var base int64
	for len(data) > 0 {
		var h zstd.Header
		if err := h.Decode(data); err != nil {
			return bad(err.Error())
		}
		if h.Skippable || h.FrameContentSize > maxFrame {
			return bad("not written by Eqlytics")
		}
		n := h.HeaderSize
		for last := false; !last; {
			if n+3 > len(data) {
				return bad("the file is cut short")
			}
			// Block header: last block (1 bit), type (2 bits), size (21 bits).
			b := int(data[n]) | int(data[n+1])<<8 | int(data[n+2])<<16
			last = b&1 == 1
			n += 3
			if b>>1&3 == 1 { // one byte, repeated
				n++
			} else {
				n += b >> 3
			}
		}
		if h.HasCheckSum {
			n += 4
		}
		if n > len(data) {
			return bad("the file is cut short")
		}
		frame, at := data[:n], base
		size := int64(h.FrameContentSize)
		if !h.HasFCS { // zstd leaves the size out of frames under 256 bytes
			text, err := dec.DecodeAll(frame, nil)
			if err != nil {
				return bad(err.Error())
			}
			size = int64(len(text))
		}
		out = append(out, chunk{base: at, size: size, read: func(buf []byte) ([]byte, int64, error) {
			text, err := dec.DecodeAll(frame, buf[:0])
			return text, at, err
		}})
		base += size
		data = data[n:]
	}
	return out, nil
}
