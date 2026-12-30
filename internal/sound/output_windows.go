package sound

import (
	"fmt"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

// otoOutput plays through WASAPI.
type otoOutput struct {
	once sync.Once
	ctx  *oto.Context
	err  error
}

func newOutput() output { return &otoOutput{} }

func (o *otoOutput) play(samples []float32, stop <-chan struct{}) error {
	o.once.Do(func() {
		var ready chan struct{}
		o.ctx, ready, o.err = oto.NewContext(&oto.NewContextOptions{
			SampleRate: Rate, ChannelCount: 2, Format: oto.FormatFloat32LE,
			BufferSize: 20 * time.Millisecond, ApplicationName: "Eqlytics",
		})
		if o.err == nil {
			<-ready
		}
	})
	if o.err == nil {
		o.err = o.ctx.Err()
	}
	if o.err != nil {
		return fmt.Errorf("Windows sound: %w", o.err)
	}
	p := o.ctx.NewPlayer(&reader{samples: samples, stop: stop})
	p.SetBufferSize(Rate * 8 / 20) // 50 ms, so that stop works at once
	p.Play()
	// Without a sound device it would never end.
	end := time.Now().Add(time.Duration(len(samples)/2)*time.Second/Rate + 2*time.Second)
	for p.IsPlaying() && time.Now().Before(end) {
		time.Sleep(5 * time.Millisecond)
	}
	return p.Err()
}
