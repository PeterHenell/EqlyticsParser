package sound

import (
	"errors"
	"sync"
)

// Player plays sounds and speaks. Its methods return at once.
type Player struct {
	out    output
	speech *speaker

	mu     sync.Mutex
	volume int
	mute   bool
	err    error            // of the last sound
	stop   chan struct{}    // closed to silence everything
	clips  map[string]*Clip // built-in sounds by name, files by path
	size   int              // samples in clips
}

// maxKept is how many samples of decoded sounds stay in memory (about 60 MB).
const maxKept = 16 << 20

// NewPlayer creates a player. The voice that can be downloaded goes to
// voiceDir, spoken phrases are kept in cacheDir.
func NewPlayer(voiceDir, cacheDir string) *Player {
	p := &Player{out: newOutput(), volume: 100, stop: make(chan struct{}), clips: map[string]*Clip{}}
	p.speech = newSpeaker(p, voiceDir, cacheDir)
	return p
}

// Set changes the main volume (0 to 100), mute, and the voice ("" is the
// system's own choice; only Windows has several).
func (p *Player) Set(volume int, mute bool, voice string) {
	p.mu.Lock()
	p.volume = max(0, min(100, volume))
	if mute && !p.mute {
		close(p.stop)
		p.stop = make(chan struct{})
	}
	p.mute = mute
	p.mu.Unlock()
	if mute {
		p.speech.clear()
	}
	p.speech.setVoice(voice)
}

// Err is why the last sound did not play, or nil.
func (p *Player) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func (p *Player) setErr(err error) {
	p.mu.Lock()
	p.err = err
	p.mu.Unlock()
}

// Play plays a built-in sound, or the file at path when name is "". volume
// is a percentage of the main volume; 0 means 100.
func (p *Player) Play(name, path string, volume int) {
	if p.muted() {
		return
	}
	go func() {
		c, err := p.clip(name, path)
		if err == nil {
			err = p.play(c, volume, nil)
		}
		p.setErr(err)
	}()
}

// Preload decodes a file ahead of its first use.
func (p *Player) Preload(path string) { _, _ = p.clip("", path) }

func (p *Player) muted() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mute
}

func (p *Player) clip(name, path string) (*Clip, error) {
	key := name
	if name == "" {
		key = path
	}
	p.mu.Lock()
	c := p.clips[key]
	p.mu.Unlock()
	if c != nil {
		return c, nil
	}
	if name != "" {
		if c = Builtin(name); c == nil {
			return nil, errors.New("no built-in sound named " + name)
		}
	} else {
		var err error
		if c, err = Load(path); err != nil {
			return nil, err
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.size+len(c.samples) > maxKept {
		clear(p.clips)
		p.size = 0
	}
	p.clips[key] = c
	p.size += len(c.samples)
	return c, nil
}

// Forget drops decoded files, because they may have changed on disk.
func (p *Player) Forget() {
	p.mu.Lock()
	defer p.mu.Unlock()
	clear(p.clips)
	p.size = 0
}

// play returns when the clip has ended or stop or the mute switch ended it.
func (p *Player) play(c *Clip, volume int, stop <-chan struct{}) error {
	p.mu.Lock()
	if p.mute {
		p.mu.Unlock()
		return nil
	}
	silence, level := p.stop, p.volume
	p.mu.Unlock()
	if volume <= 0 {
		volume = 100
	}
	// Squared, because hearing is not linear: half way sounds half as loud.
	f := float32(min(volume, 100)*level) / 10000
	f *= f
	samples := make([]float32, len(c.samples))
	for i, v := range c.samples {
		samples[i] = v * f
	}
	both, done := make(chan struct{}), make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-silence:
			close(both)
		case <-stop:
			close(both)
		case <-done:
		}
	}()
	return p.out.play(samples, both)
}

// Close ends the speech process.
func (p *Player) Close() { p.speech.close() }
