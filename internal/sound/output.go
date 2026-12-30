// Package sound plays alerts and speaks. Sounds are decoded once and kept, so
// that playing one again starts at once.
package sound

import (
	"io"
	"math"
	"sync"
)

// output is the system's audio.
type output interface {
	// play plays the samples on top of what plays already and returns at
	// their end, or early when stop is closed.
	play(samples []float32, stop <-chan struct{}) error
}

// reader hands out a clip once, as 32-bit floats.
type reader struct {
	mu      sync.Mutex
	samples []float32
	stop    <-chan struct{}
}

// Read fills p with little-endian samples (Windows).
func (r *reader) Read(p []byte) (int, error) {
	buf := make([]float32, len(p)/4)
	n, err := r.floats(buf)
	for i, v := range buf[:n] {
		u := math.Float32bits(v)
		p[4*i], p[4*i+1], p[4*i+2], p[4*i+3] = byte(u), byte(u>>8), byte(u>>16), byte(u>>24)
	}
	return 4 * n, err
}

func (r *reader) floats(out []float32) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-r.stop:
		return 0, io.EOF
	default:
	}
	n := copy(out, r.samples)
	r.samples = r.samples[n:]
	if n == 0 && len(out) > 0 {
		return 0, io.EOF
	}
	return n, nil
}
