package sound

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// sapiVoice is the speech built into Windows. COM objects belong to the
// thread that made them, so one goroutine does all the work.
type sapiVoice struct {
	id    string
	calls chan sapiCall
}

type sapiCall struct {
	text string
	out  chan sapiResult
}

type sapiResult struct {
	wav []byte
	err error
}

const (
	sapiRate      = 22050
	saft22kHz16   = 22 // SAFT22kHz16BitMono
	svsfIsNotXML  = 16
	sFalse        = 1
	rpcChangeMode = 0x80010106
)

type downloader struct{}

// Speech reports the voices of Windows.
func (p *Player) Speech() SpeechStatus {
	st := SpeechStatus{Voices: sapiVoices()}
	if len(st.Voices) > 0 {
		st.Engine = "windows"
	}
	return st
}

// DownloadVoice does nothing: Windows has voices.
func (p *Player) DownloadVoice() error { return errors.New("Windows has its own voices") }

// onCOM runs f on a thread of its own with COM started.
func onCOM(f func() error) error {
	errs := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
			var oe *ole.OleError
			if !errors.As(err, &oe) || oe.Code() != sFalse && oe.Code() != rpcChangeMode {
				errs <- err
				return
			}
		}
		defer ole.CoUninitialize()
		errs <- f()
	}()
	return <-errs
}

var (
	voicesOnce sync.Once
	voices     = []string{}
)

// sapiVoices lists the installed voices.
func sapiVoices() []string {
	voicesOnce.Do(func() {
		_ = onCOM(func() error {
			v, err := newObject("SAPI.SpVoice")
			if err != nil {
				return err
			}
			defer v.Release()
			return eachVoice(v, func(name string, _ *ole.IDispatch) bool {
				voices = append(voices, name)
				return true
			})
		})
	})
	return voices
}

func newObject(id string) (*ole.IDispatch, error) {
	u, err := oleutil.CreateObject(id)
	if err != nil {
		return nil, err
	}
	defer u.Release()
	return u.QueryInterface(ole.IID_IDispatch)
}

func eachVoice(v *ole.IDispatch, f func(name string, token *ole.IDispatch) bool) error {
	list, err := oleutil.CallMethod(v, "GetVoices")
	if err != nil {
		return err
	}
	tokens := list.ToIDispatch()
	defer tokens.Release()
	n, err := oleutil.GetProperty(tokens, "Count")
	if err != nil {
		return err
	}
	for i := 0; i < int(n.Val); i++ {
		item, err := oleutil.CallMethod(tokens, "Item", i)
		if err != nil {
			return err
		}
		token := item.ToIDispatch()
		desc, err := oleutil.CallMethod(token, "GetDescription")
		more := err != nil || f(desc.ToString(), token)
		token.Release()
		if !more {
			break
		}
	}
	return nil
}

func openVoice(_, want string) (voice, error) {
	s := &sapiVoice{id: "windows " + want, calls: make(chan sapiCall)}
	ready := make(chan error, 1)
	go func() {
		err := onCOM(func() error {
			v, err := newObject("SAPI.SpVoice")
			if err != nil {
				return err
			}
			defer v.Release()
			if want != "" {
				_ = eachVoice(v, func(name string, token *ole.IDispatch) bool {
					if name != want {
						return true
					}
					_, _ = oleutil.PutPropertyRef(v, "Voice", token)
					return false
				}) // a voice that is gone: the default one speaks
			}
			ready <- nil
			for c := range s.calls {
				wav, err := sapiRender(v, c.text)
				c.out <- sapiResult{wav, err}
			}
			return nil
		})
		if err != nil {
			ready <- err
		}
	}()
	if err := <-ready; err != nil {
		return nil, fmt.Errorf("Windows speech: %w", err)
	}
	return s, nil
}

func (s *sapiVoice) name() string { return s.id }

func (s *sapiVoice) render(text string, _ <-chan struct{}) ([]byte, error) {
	out := make(chan sapiResult, 1)
	s.calls <- sapiCall{text, out}
	r := <-out
	if r.err != nil {
		return nil, fmt.Errorf("Windows speech: %w", r.err)
	}
	return r.wav, nil
}

func (s *sapiVoice) close() { close(s.calls) }

func sapiRender(v *ole.IDispatch, text string) ([]byte, error) {
	mem, err := newObject("SAPI.SpMemoryStream")
	if err != nil {
		return nil, err
	}
	defer mem.Release()
	f, err := oleutil.GetProperty(mem, "Format")
	if err != nil {
		return nil, err
	}
	format := f.ToIDispatch()
	defer format.Release()
	if _, err := oleutil.PutProperty(format, "Type", saft22kHz16); err != nil {
		return nil, err
	}
	if _, err := oleutil.PutPropertyRef(mem, "Format", format); err != nil {
		return nil, err
	}
	if _, err := oleutil.PutPropertyRef(v, "AudioOutputStream", mem); err != nil {
		return nil, err
	}
	if _, err := oleutil.CallMethod(v, "Speak", text, svsfIsNotXML); err != nil {
		return nil, err
	}
	data, err := oleutil.CallMethod(mem, "GetData")
	if err != nil {
		return nil, err
	}
	defer data.Clear()
	arr := data.ToArray()
	if arr == nil {
		return nil, errors.New("no sound came back")
	}
	return wavFile(arr.ToByteArray(), sapiRate), nil
}

// wavFile puts a header in front of 16-bit mono samples.
func wavFile(pcm []byte, rate int) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF")
	le := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	le(uint32(36 + len(pcm)))
	b.WriteString("WAVEfmt ")
	le(uint32(16))
	le([]uint16{1, 1})
	le([]uint32{uint32(rate), uint32(rate * 2)})
	le([]uint16{2, 16})
	b.WriteString("data")
	le(uint32(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}
