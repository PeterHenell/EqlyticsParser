package sound

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The downloaded voice inside voiceDir.
const (
	piperProgram = "piper/piper"
	piperModel   = "voice/en_US-ljspeech-medium.onnx"
)

func piperInstalled(dir string) bool {
	for _, f := range []string{piperProgram, piperModel, piperModel + ".json"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	return true
}

func openVoice(dir, _ string) (voice, error) {
	if piperInstalled(dir) {
		return &piperVoice{dir: dir}, nil
	}
	if desktopSpeaks() {
		return desktopVoice{}, nil
	}
	return nil, errNoVoice
}

// Speech reports what can speak.
func (p *Player) Speech() SpeechStatus {
	st := SpeechStatus{Voices: []string{}}
	dir := p.speech.voiceDir
	if piperInstalled(dir) {
		st.Engine = "piper"
		return st
	}
	if desktopSpeaks() {
		st.Engine = "desktop"
	}
	st.Download = p.speech.download.status()
	return st
}

// desktopCheck remembers the last answer of desktopSpeaks: the settings page
// asks every two seconds.
var desktopCheck struct {
	sync.Mutex
	at     time.Time
	speaks bool
}

// desktopSpeaks reports whether the desktop's speech service has a voice. On
// Arch and its relatives it comes without one: spd-say is there, but only its
// "dummy" module answers and nothing is spoken.
func desktopSpeaks() bool {
	d := &desktopCheck
	d.Lock()
	defer d.Unlock()
	if d.at.IsZero() || time.Since(d.at) > time.Minute {
		d.speaks = listsVoice(desktopVoices())
		d.at = time.Now()
	}
	return d.speaks
}

func desktopVoices() string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "spd-say", "--list-synthesis-voices")
	// The service that spd-say may start can keep the output open.
	cmd.WaitDelay = 300 * time.Millisecond
	out, err := cmd.Output()
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return ""
	}
	return string(out)
}

// listsVoice looks for a real voice in the table that spd-say prints: a line
// of headings, then a voice per line.
func listsVoice(table string) bool {
	lines := strings.Split(strings.TrimSpace(table), "\n")
	for _, l := range lines[1:] {
		if f := strings.Fields(l); len(f) > 0 && f[0] != "dummy" {
			return true
		}
	}
	return false
}

// piperVoice keeps one Piper process running: it reads a line of text and
// answers with the path of the WAV file it wrote.
type piperVoice struct {
	dir   string
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines chan string
	tmp   string
}

func (v *piperVoice) name() string { return "piper en_US-ljspeech-medium" }

func (v *piperVoice) start() error {
	tmp, err := os.MkdirTemp("", "eqlytics-speech-")
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(v.dir, piperProgram), "--model", filepath.Join(v.dir, piperModel), "--output_dir", tmp, "--quiet")
	in, err := cmd.StdinPipe()
	if err == nil {
		var out io.ReadCloser
		if out, err = cmd.StdoutPipe(); err == nil {
			if err = cmd.Start(); err == nil {
				lines := make(chan string, 1)
				go func() {
					sc := bufio.NewScanner(out)
					for sc.Scan() {
						lines <- sc.Text()
					}
					close(lines)
				}()
				v.cmd, v.in, v.lines, v.tmp = cmd, in, lines, tmp
				return nil
			}
		}
	}
	os.RemoveAll(tmp)
	return fmt.Errorf("Piper does not start: %w", err)
}

// renderTimeout is generous: a slow disk may take seconds to load the voice.
const renderTimeout = 20 * time.Second

func (v *piperVoice) render(text string, _ <-chan struct{}) ([]byte, error) {
	for try := 0; ; try++ {
		fresh := v.cmd == nil
		if fresh {
			if err := v.start(); err != nil {
				return nil, err
			}
		}
		b, err := v.ask(text)
		if err == nil {
			return b, nil
		}
		v.close()
		if fresh || try > 0 {
			return nil, err
		}
		// It ran for a while and died: start it again once.
	}
}

func (v *piperVoice) ask(text string) ([]byte, error) {
	if _, err := io.WriteString(v.in, text+"\n"); err != nil {
		return nil, fmt.Errorf("Piper has stopped: %w", err)
	}
	select {
	case path, ok := <-v.lines:
		if !ok {
			return nil, errors.New("Piper has stopped")
		}
		path = strings.TrimSpace(path)
		defer os.Remove(path)
		return os.ReadFile(path)
	case <-time.After(renderTimeout):
		return nil, errors.New("Piper does not answer")
	}
}

func (v *piperVoice) close() {
	if v.cmd == nil {
		return
	}
	v.in.Close()
	_ = v.cmd.Process.Kill()
	go func(lines chan string) {
		for range lines { // let the reader end
		}
	}(v.lines)
	_ = v.cmd.Wait()
	os.RemoveAll(v.tmp)
	v.cmd = nil
}

// desktopVoice hands text to the desktop's speech service.
type desktopVoice struct{}

func (desktopVoice) name() string  { return "desktop" }
func (desktopVoice) close()        {}
func (desktopVoice) speaksItself() {}

func (desktopVoice) render(text string, stop <-chan struct{}) ([]byte, error) {
	cmd := exec.Command("spd-say", "--wait", "--application-name", "Eqlytics", "--", text)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return nil, fmt.Errorf("the speech service of the desktop (spd-say): %w", err)
		}
	case <-stop:
		_ = exec.Command("spd-say", "--cancel").Run()
		_ = cmd.Process.Kill()
	case <-time.After(renderTimeout):
		_ = cmd.Process.Kill()
		return nil, errors.New("the speech service of the desktop (spd-say) does not answer")
	}
	return nil, nil
}
