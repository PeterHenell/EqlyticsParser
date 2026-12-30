package sound

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/go-mp3"
	"github.com/jfreymuth/oggvorbis"
)

// Rate is the sample rate of a Clip.
const Rate = 48000

// maxLength cuts a long file: this plays alerts, not music.
const maxLength = 60 * time.Second

// Clip is a sound ready to play: 48 kHz, stereo, interleaved.
type Clip struct{ samples []float32 }

// Length is how long the clip plays.
func (c *Clip) Length() time.Duration {
	return time.Duration(len(c.samples)/2) * time.Second / Rate
}

// Load reads a WAV, MP3 or Ogg Vorbis file.
func Load(path string) (*Clip, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c *Clip
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		c, err = decodeWAV(b)
	case ".mp3":
		c, err = decodeMP3(b)
	case ".ogg":
		c, err = decodeOgg(b)
	default:
		err = errors.New("not a WAV, MP3 or Ogg file")
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return c, nil
}

// limit is how many frames of a file at that rate are used.
func limit(rate int) int { return int(maxLength/time.Second) * rate }

func decodeOgg(b []byte) (c *Clip, err error) {
	defer recovered(&err)
	r, err := oggvorbis.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	ch, rate := r.Channels(), r.SampleRate()
	if ch < 1 || rate < 1 {
		return nil, errDamaged
	}
	var all []float32
	buf := make([]float32, 8192*ch)
	for len(all) < limit(rate)*ch {
		n, err := r.Read(buf)
		all = append(all, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	return newClip(all, ch, rate)
}

func decodeMP3(b []byte) (c *Clip, err error) {
	defer recovered(&err)
	d, err := mp3.NewDecoder(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	rate := d.SampleRate() // always 16-bit stereo
	pcm, err := io.ReadAll(io.LimitReader(d, int64(limit(rate))*4))
	if err != nil {
		return nil, err
	}
	all := make([]float32, len(pcm)/2)
	for i := range all {
		all[i] = float32(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) / 32768
	}
	return newClip(all, 2, rate)
}

var errDamaged = errors.New("the file is damaged or of an unknown kind")

// recovered turns a decoder's panic on a damaged file into an error.
func recovered(err *error) {
	if recover() != nil {
		*err = errDamaged
	}
}

func decodeWAV(b []byte) (*Clip, error) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, errDamaged
	}
	var format, ch, bits, rate int
	for p := 12; p+8 <= len(b); {
		id, size := string(b[p:p+4]), int(binary.LittleEndian.Uint32(b[p+4:]))
		p += 8
		body := b[p:]
		if size < len(body) { // a stream may state a size that is too large
			body = body[:size]
		}
		switch {
		case id == "fmt " && len(body) >= 16:
			format, ch = int(binary.LittleEndian.Uint16(body)), int(binary.LittleEndian.Uint16(body[2:]))
			rate, bits = int(binary.LittleEndian.Uint32(body[4:])), int(binary.LittleEndian.Uint16(body[14:]))
			if format == 0xfffe && len(body) >= 26 { // extensible: the kind comes later
				format = int(binary.LittleEndian.Uint16(body[24:]))
			}
		case id == "data":
			return decodePCM(body, format, ch, bits, rate)
		}
		p += size + size%2
		if size < 0 || p < 0 {
			break
		}
	}
	return nil, errDamaged
}

func decodePCM(b []byte, format, ch, bits, rate int) (*Clip, error) {
	if ch < 1 || ch > 8 || rate < 1000 || rate > 400000 {
		return nil, errDamaged
	}
	var one func([]byte) float32
	switch {
	case format == 1 && bits == 8:
		one = func(b []byte) float32 { return (float32(b[0]) - 128) / 128 }
	case format == 1 && bits == 16:
		one = func(b []byte) float32 { return float32(int16(binary.LittleEndian.Uint16(b))) / 32768 }
	case format == 1 && bits == 24:
		one = func(b []byte) float32 {
			return float32(int32(uint32(b[0])<<8|uint32(b[1])<<16|uint32(b[2])<<24)>>8) / (1 << 23)
		}
	case format == 1 && bits == 32:
		one = func(b []byte) float32 { return float32(int32(binary.LittleEndian.Uint32(b))) / (1 << 31) }
	case format == 3 && bits == 32:
		one = func(b []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b)) }
	default:
		return nil, fmt.Errorf("WAV format %d with %d bits is not supported; save it as 16-bit PCM", format, bits)
	}
	size := bits / 8
	n := min(len(b)/size, limit(rate)*ch)
	all := make([]float32, n)
	for i := range all {
		all[i] = one(b[i*size:])
	}
	return newClip(all, ch, rate)
}

// newClip converts to stereo at Rate.
func newClip(in []float32, ch, rate int) (*Clip, error) {
	frames := len(in) / ch
	if frames == 0 {
		return nil, errors.New("the file holds no sound")
	}
	at := func(frame, side int) float32 {
		v := in[min(frame, frames-1)*ch+min(side, ch-1)]
		if v != v { // not a number
			return 0
		}
		return max(-1, min(1, v))
	}
	n := int(int64(frames) * Rate / int64(rate))
	c := &Clip{samples: make([]float32, 2*n)}
	for i := range n {
		pos := float64(i) * float64(rate) / Rate
		f := int(pos)
		part := float32(pos - float64(f))
		for side := range 2 {
			a := at(f, side)
			c.samples[2*i+side] = a + (at(f+1, side)-a)*part
		}
	}
	return c, nil
}
