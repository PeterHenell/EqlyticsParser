package sound

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// voice turns text into sound.
type voice interface {
	// name identifies the voice; phrases are kept per name.
	name() string
	// render returns the text as a WAV file, or nil when the voice has
	// spoken it by itself. stop ends that early.
	render(text string, stop <-chan struct{}) ([]byte, error)
	close()
}

// errNoVoice means that this computer cannot speak yet.
var errNoVoice = errors.New("no voice is installed")

// maxWaiting is how many phrases wait at most: what is spoken much later
// than it happened only confuses.
const maxWaiting = 5

// maxText cuts a long phrase.
const maxText = 300

// speaker speaks one phrase after the other, apart from the sounds.
type speaker struct {
	player   *Player
	voiceDir string
	cacheDir string
	download downloader

	render sync.Mutex // guards voice; held while it works
	voice  voice

	mu      sync.Mutex
	want    string // the voice picked in the settings
	waiting []string
	stop    chan struct{} // closed to interrupt the current phrase
	err     error
	wake    chan struct{}
	phrases []string // to prepare
	prepare chan []string
	done    chan struct{}
	once    sync.Once
}

func newSpeaker(p *Player, voiceDir, cacheDir string) *speaker {
	s := &speaker{player: p, voiceDir: voiceDir, cacheDir: cacheDir, stop: make(chan struct{}),
		wake: make(chan struct{}, 1), prepare: make(chan []string, 1), done: make(chan struct{})}
	go s.speak()
	go s.prepareLoop()
	return s
}

// Say speaks text after what is being spoken, or instead of it with interrupt.
func (p *Player) Say(text string, interrupt bool) {
	text = cleanText(text)
	if text == "" || p.muted() {
		return
	}
	s := p.speech
	if interrupt {
		s.clear()
	}
	s.mu.Lock()
	if len(s.waiting) < maxWaiting {
		s.waiting = append(s.waiting, text)
	}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Prepare turns phrases into sound ahead of time, in the background. A later
// call replaces an earlier one.
func (p *Player) Prepare(phrases []string) {
	s := p.speech
	s.mu.Lock()
	defer s.mu.Unlock()
	s.phrases = phrases
	s.queue()
}

// queue hands the phrases to prepareLoop. The caller holds s.mu.
func (s *speaker) queue() {
	select {
	case <-s.prepare: // not started yet
	default:
	}
	s.prepare <- s.phrases
}

// SpeechErr is why the last phrase was not spoken, or nil.
func (p *Player) SpeechErr() error {
	p.speech.mu.Lock()
	defer p.speech.mu.Unlock()
	return p.speech.err
}

func cleanText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxText {
		s = string(r[:maxText])
	}
	return s
}

// clear drops what waits and ends the current phrase.
func (s *speaker) clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waiting = nil
	close(s.stop)
	s.stop = make(chan struct{})
}

func (s *speaker) speak() {
	for {
		s.mu.Lock()
		text, stop := "", s.stop
		if len(s.waiting) > 0 {
			text = s.waiting[0]
			s.waiting = s.waiting[1:]
		}
		s.mu.Unlock()
		if text == "" {
			select {
			case <-s.done:
				return
			case <-s.wake:
			}
			continue
		}
		c, err := s.phrase(text, stop)
		if err == nil && c != nil {
			select {
			case <-stop:
			default:
				err = s.player.play(c, 100, stop)
			}
		}
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
	}
}

// phrase returns the spoken text, or nil when it has been spoken already.
func (s *speaker) phrase(text string, stop <-chan struct{}) (*Clip, error) {
	s.render.Lock()
	defer s.render.Unlock()
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(s.kept(v, text))
	if err != nil {
		if b, err = v.render(text, stop); err != nil || b == nil {
			return nil, err
		}
	}
	return decodeWAV(b)
}

// kept is the file for a phrase that was prepared.
func (s *speaker) kept(v voice, text string) string {
	sum := sha256.Sum256([]byte(v.name() + "\x00" + text))
	return filepath.Join(s.cacheDir, hex.EncodeToString(sum[:12])+".wav")
}

// current returns the voice to use, starting it when needed. The caller
// holds s.render.
func (s *speaker) current() (voice, error) {
	if s.voice == nil {
		s.mu.Lock()
		want := s.want
		s.mu.Unlock()
		v, err := openVoice(s.voiceDir, want)
		if err != nil {
			return nil, err
		}
		s.voice = v
	}
	return s.voice, nil
}

func (s *speaker) setVoice(name string) {
	s.mu.Lock()
	same := name == s.want
	s.want = name
	s.mu.Unlock()
	if !same {
		s.changed()
	}
}

// changed switches to the voice that is right now.
func (s *speaker) changed() {
	s.render.Lock()
	s.reset()
	s.render.Unlock()
	s.mu.Lock()
	s.queue()
	s.mu.Unlock()
}

// reset drops the voice, so that the next phrase picks one again. The caller
// holds s.render.
func (s *speaker) reset() {
	if s.voice != nil {
		s.voice.close()
		s.voice = nil
	}
}

// keepFor is how long a prepared phrase stays on disk without being wanted.
const keepFor = 60 * 24 * time.Hour

func (s *speaker) prepareLoop() {
	for {
		var phrases []string
		select {
		case <-s.done:
			return
		case phrases = <-s.prepare:
		}
		s.prune()
		for _, text := range phrases {
			if text = cleanText(text); text == "" {
				continue
			}
			if len(s.prepare) > 0 || !s.keep(text) {
				break // newer phrases, or no voice that can do it
			}
		}
	}
}

// keep saves one phrase to disk. It reports false when there is no point in
// going on with others.
func (s *speaker) keep(text string) bool {
	select {
	case <-s.done:
		return false
	default:
	}
	s.render.Lock()
	defer s.render.Unlock()
	v, err := s.current()
	if err != nil {
		return false
	}
	if _, direct := v.(speaksItself); direct {
		return false
	}
	path := s.kept(v, text)
	if now := time.Now(); os.Chtimes(path, now, now) == nil {
		return true
	}
	b, err := v.render(text, nil)
	if err != nil {
		return false
	}
	if os.MkdirAll(s.cacheDir, 0o755) != nil {
		return false
	}
	if os.WriteFile(path+".tmp", b, 0o644) != nil {
		return false
	}
	return os.Rename(path+".tmp", path) == nil
}

// speaksItself marks a voice that plays the sound by itself.
type speaksItself interface{ speaksItself() }

func (s *speaker) prune() {
	files, _ := filepath.Glob(filepath.Join(s.cacheDir, "*.wav"))
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil && time.Since(fi.ModTime()) > keepFor {
			os.Remove(f)
		}
	}
}

func (s *speaker) close() {
	s.once.Do(func() {
		close(s.done)
		s.clear()
		s.render.Lock()
		defer s.render.Unlock()
		s.reset()
	})
}

// SpeechStatus tells the settings page what can speak.
type SpeechStatus struct {
	// Engine is "piper", "desktop", "windows", or "" when nothing can speak.
	Engine string `json:"engine"`
	// Voices can be picked by name (Windows).
	Voices []string `json:"voices"`
	// Download is set where a better voice can be downloaded.
	Download *Download `json:"download,omitempty"`
}

// Download is the state of the voice download.
type Download struct {
	State string `json:"state"` // "available", "running", "failed"
	Bytes int64  `json:"bytes"` // its size
	Done  int64  `json:"done"`
	Error string `json:"error,omitempty"`
}
