package sound

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/trigger"
)

func peak(c *Clip) float64 {
	top := 0.0
	for _, v := range c.samples {
		top = max(top, math.Abs(float64(v)))
	}
	return top
}

func TestBuiltin(t *testing.T) {
	for _, name := range trigger.Sounds {
		c := Builtin(name)
		if c == nil {
			t.Fatalf("no sound for %q", name)
		}
		if p := peak(c); p < 0.5 || p > 1 {
			t.Errorf("%s: peak %.2f", name, p)
		}
		if l := c.Length(); l < 50*time.Millisecond || l > 3*time.Second {
			t.Errorf("%s: length %v", name, l)
		}
		if c.samples[0] != 0 || math.Abs(float64(c.samples[len(c.samples)-1])) > 0.01 {
			t.Errorf("%s: starts or ends with a click", name)
		}
	}
	if Builtin("nope") != nil {
		t.Error("made a sound for an unknown name")
	}
}

// wav builds a file; samples are bytes per the format.
func wav(format, ch, rate, bits int, data []byte) []byte {
	b := []byte("RIFF\xff\xff\xff\xffWAVEfmt \x10\x00\x00\x00")
	b = binary.LittleEndian.AppendUint16(b, uint16(format))
	b = binary.LittleEndian.AppendUint16(b, uint16(ch))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate*ch*bits/8))
	b = binary.LittleEndian.AppendUint16(b, uint16(ch*bits/8))
	b = binary.LittleEndian.AppendUint16(b, uint16(bits))
	b = append(b, "LIST\x03\x00\x00\x00abc\x00data"...) // an odd chunk is padded
	b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	return append(b, data...)
}

func TestDecodeWAV(t *testing.T) {
	half := func(format, bits int) []byte {
		switch {
		case format == 3:
			return binary.LittleEndian.AppendUint32(nil, math.Float32bits(0.5))
		case bits == 8:
			return []byte{192}
		case bits == 16:
			return []byte{0, 0x40}
		case bits == 24:
			return []byte{0, 0, 0x40}
		}
		return []byte{0, 0, 0, 0x40}
	}
	for _, f := range [][2]int{{1, 8}, {1, 16}, {1, 24}, {1, 32}, {3, 32}} {
		for ch := 1; ch <= 2; ch++ {
			var data []byte
			for range 22050 * ch {
				data = append(data, half(f[0], f[1])...)
			}
			c, err := decodeWAV(wav(f[0], ch, 22050, f[1], data))
			if err != nil {
				t.Fatalf("%v: %v", f, err)
			}
			if c.Length() != time.Second || c.samples[1000] != 0.5 || c.samples[1001] != 0.5 {
				t.Errorf("format %v, %d channels: %v, %v", f, ch, c.Length(), c.samples[1000:1002])
			}
		}
	}
	for _, bad := range [][]byte{nil, []byte("RIFF"), wav(1, 0, 22050, 16, []byte{1, 2}), wav(1, 1, 22050, 16, nil), wav(85, 1, 22050, 16, []byte{1, 2})} {
		if _, err := decodeWAV(bad); err == nil {
			t.Errorf("no error for a bad file of %d bytes", len(bad))
		}
	}
}

func TestLoadFiles(t *testing.T) {
	for _, f := range []string{"beep.mp3", "beep.ogg"} {
		c, err := Load(filepath.Join("testdata", f))
		if err != nil {
			t.Fatal(err)
		}
		if l := c.Length(); l < 280*time.Millisecond || l > 400*time.Millisecond || peak(c) < 0.05 {
			t.Errorf("%s: length %v, peak %.2f", f, l, peak(c))
		}
		b, _ := os.ReadFile(filepath.Join("testdata", f))
		cut := filepath.Join(t.TempDir(), f)
		for n := 0; n < len(b); n += 97 { // damaged files must not stop the app
			os.WriteFile(cut, append(b[:n:n], b[min(n+200, len(b)):]...), 0o644)
			_, _ = Load(cut)
		}
	}
	if _, err := Load("testdata/none.wav"); err == nil {
		t.Error("no error for a missing file")
	}
}

type fakeOutput struct {
	mu     sync.Mutex
	played [][]float32
	block  bool
}

func (f *fakeOutput) play(s []float32, stop <-chan struct{}) error {
	f.mu.Lock()
	f.played = append(f.played, s)
	f.mu.Unlock()
	if f.block {
		<-stop
	}
	return nil
}

func (f *fakeOutput) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.played)
}

type fakeVoice struct {
	mu   sync.Mutex
	said []string
}

func (v *fakeVoice) name() string { return "fake" }
func (v *fakeVoice) close()       {}
func (v *fakeVoice) render(s string, _ <-chan struct{}) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.said = append(v.said, s)
	return wav(1, 1, 22050, 16, make([]byte, 2000)), nil
}
func (v *fakeVoice) all() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]string{}, v.said...)
}

func testPlayer(t *testing.T, block bool) (*Player, *fakeOutput, *fakeVoice) {
	p := NewPlayer(filepath.Join(t.TempDir(), "voice"), t.TempDir())
	t.Cleanup(p.Close)
	o, v := &fakeOutput{block: block}, &fakeVoice{}
	p.out, p.speech.voice = o, v
	return p, o, v
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 400 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("waited in vain for " + what)
}

func TestVolumeAndMute(t *testing.T) {
	p, o, _ := testPlayer(t, true)
	p.Set(50, false, "")
	p.Play("alarm", "", 0)
	until(t, "the sound", func() bool { return o.count() == 1 })
	if got := peak(&Clip{o.played[0]}); math.Abs(got-0.75/4) > 0.01 {
		t.Errorf("peak at half volume: %.3f", got)
	}
	p.Set(50, true, "") // ends the blocked sound
	p.Play("alarm", "", 0)
	p.Say("hello", false)
	time.Sleep(50 * time.Millisecond)
	if o.count() != 1 {
		t.Error("played while muted")
	}
}

func TestSpeechQueue(t *testing.T) {
	p, o, v := testPlayer(t, true)
	p.Say("first", false)
	until(t, "the first phrase", func() bool { return o.count() == 1 })
	for range 10 {
		p.Say("later", false)
	}
	p.Say("  now\n listen ", true)
	until(t, "the interrupting phrase", func() bool { return o.count() == 2 })
	if got := v.all(); len(got) != 2 || got[1] != "now listen" {
		t.Errorf("said %q", got)
	}
}

func TestPreparedPhrases(t *testing.T) {
	p, o, v := testPlayer(t, false)
	p.Prepare([]string{"heal now", "", "run"})
	until(t, "two prepared phrases", func() bool {
		files, _ := filepath.Glob(filepath.Join(p.speech.cacheDir, "*.wav"))
		return len(files) == 2
	})
	p.Say("run", false)
	until(t, "the phrase", func() bool { return o.count() == 1 })
	if got := v.all(); len(got) != 2 {
		t.Errorf("a prepared phrase was made again: %q", got)
	}
}

// TestRealOutput plays on this computer when EQLYTICS_TEST_SOUND is set.
func TestRealOutput(t *testing.T) {
	if os.Getenv("EQLYTICS_TEST_SOUND") == "" {
		t.Skip("EQLYTICS_TEST_SOUND is not set")
	}
	p := NewPlayer(os.Getenv("EQLYTICS_TEST_VOICE"), t.TempDir())
	defer p.Close()
	for _, name := range trigger.Sounds {
		c, start := Builtin(name), time.Now()
		if err := p.play(c, 0, nil); err != nil {
			t.Fatal(err)
		}
		took := time.Since(start)
		t.Logf("%s: %v long, returned after %v", name, c.Length(), took)
		if took < c.Length()*8/10 || took > c.Length()+time.Second {
			t.Errorf("%s was not played in full", name)
		}
	}
	stop, start := make(chan struct{}), time.Now()
	time.AfterFunc(100*time.Millisecond, func() { close(stop) })
	if err := p.play(Builtin("bell"), 0, stop); err != nil || time.Since(start) > 700*time.Millisecond {
		t.Errorf("stop: %v after %v", err, time.Since(start))
	}
}

// TestRealVoice speaks with this computer's voice when EQLYTICS_TEST_VOICE
// is set (on Linux to the folder of the downloaded voice).
func TestRealVoice(t *testing.T) {
	dir := os.Getenv("EQLYTICS_TEST_VOICE")
	if dir == "" {
		t.Skip("EQLYTICS_TEST_VOICE is not set")
	}
	p := NewPlayer(dir, t.TempDir())
	defer p.Close()
	t.Logf("speech: %+v", p.Speech())
	for _, text := range []string{"Heal Måns now", "Enrage in ten seconds", `Say "hello" & <run>`} {
		start := time.Now()
		c, err := p.speech.phrase(text, nil)
		if err != nil || c == nil {
			t.Fatalf("%q: %v", text, err)
		}
		t.Logf("%q: %v long, made in %v, peak %.2f", text, c.Length(), time.Since(start), peak(c))
		if c.Length() < 500*time.Millisecond || peak(c) < 0.05 {
			t.Errorf("%q: no speech", text)
		}
	}
}
