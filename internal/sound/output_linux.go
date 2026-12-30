package sound

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/jfreymuth/pulse"
)

// pulseOutput plays through PulseAudio, or PipeWire in its place.
type pulseOutput struct {
	mu     sync.Mutex
	client *pulse.Client
}

func newOutput() output { return &pulseOutput{} }

func (o *pulseOutput) connect(again bool) (*pulse.Client, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if again && o.client != nil {
		o.client.Close()
		o.client = nil
	}
	if o.client == nil {
		c, err := pulse.NewClient(pulse.ClientApplicationName("Eqlytics"),
			// Drain waits for the end of the sound within this time.
			pulse.ClientTimeout(maxLength+10*time.Second))
		if err != nil {
			return nil, fmt.Errorf("cannot reach the sound server (PipeWire or PulseAudio): %w", err)
		}
		o.client = c
	}
	return o.client, nil
}

func (o *pulseOutput) play(samples []float32, stop <-chan struct{}) error {
	r := &reader{samples: samples, stop: stop}
	src := pulse.Float32Reader(func(out []float32) (int, error) {
		n, err := r.floats(out)
		if err == io.EOF {
			err = pulse.EndOfData
		}
		return n, err
	})
	var s *pulse.PlaybackStream
	var err error
	// The sound server may have been restarted since the last sound.
	for _, again := range []bool{false, true} {
		var c *pulse.Client
		if c, err = o.connect(again); err != nil {
			return err
		}
		s, err = c.NewPlayback(src, pulse.PlaybackSampleRate(Rate), pulse.PlaybackStereo,
			pulse.PlaybackLatency(0.05), pulse.PlaybackMediaName("Trigger"))
		if err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("sound server: %w", err)
	}
	defer s.Close()
	s.Start()
	s.Drain()
	if err := s.Error(); err != nil && !errors.Is(err, pulse.EndOfData) {
		return err
	}
	return nil
}
