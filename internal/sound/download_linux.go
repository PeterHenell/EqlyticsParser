package sound

import (
	"archive/tar"
	"compress/bzip2"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// part is one file of the voice download.
type part struct {
	url, sum string
	size     int64
	bz2      bool
	// place maps a name in the archive to one in voiceDir, or "" to skip it.
	place func(name string) string
}

// voiceParts are the speech program Piper (MIT) and an English voice trained
// on LJ Speech (public domain). The checksums pin exactly these files.
var voiceParts = []part{
	{
		url:  "https://github.com/rhasspy/piper/releases/download/2023.11.14-2/piper_linux_x86_64.tar.gz",
		sum:  "a50cb45f355b7af1f6d758c1b360717877ba0a398cc8cbe6d2a7a3a26e225992",
		size: 26_460_462,
		place: func(name string) string { // everything is in piper/ already
			return name
		},
	},
	{
		url:  "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/vits-piper-en_US-ljspeech-medium.tar.bz2",
		sum:  "3dfb4b759d8be032a4903a9538d128b0fda2a06ab1de6cbc2d93a97e2dd83dba",
		size: 67_169_893,
		bz2:  true,
		place: func(name string) string {
			if strings.HasSuffix(name, ".onnx") || strings.HasSuffix(name, ".onnx.json") {
				return "voice/" + filepath.Base(name)
			}
			return ""
		},
	},
}

type downloader struct {
	mu      sync.Mutex
	running bool
	done    int64
	err     error
}

func (d *downloader) status() *Download {
	if runtime.GOARCH != "amd64" {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	st := &Download{State: "available", Done: d.done}
	for _, p := range voiceParts {
		st.Bytes += p.size
	}
	switch {
	case d.running:
		st.State = "running"
	case d.err != nil:
		st.State, st.Error = "failed", d.err.Error()
	}
	return st
}

// Write counts bytes for the progress.
func (d *downloader) Write(b []byte) (int, error) {
	d.mu.Lock()
	d.done += int64(len(b))
	d.mu.Unlock()
	return len(b), nil
}

// DownloadVoice starts downloading the voice in the background; Speech tells
// how far it is.
func (p *Player) DownloadVoice() error {
	s := p.speech
	if s.download.status() == nil {
		return errors.New("there is no voice for this kind of computer")
	}
	d := &s.download
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.running {
		return nil
	}
	d.running, d.done, d.err = true, 0, nil
	go func() {
		err := fetchVoice(s.voiceDir, d)
		if err == nil {
			s.changed()
		}
		d.mu.Lock()
		d.running, d.err = false, err
		d.mu.Unlock()
	}()
	return nil
}

var voiceClient = &http.Client{Timeout: 30 * time.Minute}

// fetchVoice downloads and unpacks to a folder next to dir, and renames it
// when complete.
func fetchVoice(dir string, progress io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".voice-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, p := range voiceParts {
		if err := fetchPart(p, tmp, progress); err != nil {
			return err
		}
	}
	if !piperInstalled(tmp) {
		return errors.New("the download is not complete")
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, dir)
}

func fetchPart(p part, dir string, progress io.Writer) error {
	res, err := voiceClient.Get(p.url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", res.Status)
	}
	f, err := os.CreateTemp(dir, "download-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, sum, progress), io.LimitReader(res.Body, p.size+1)); err != nil {
		return fmt.Errorf("download: %w", err)
	}
	if hex.EncodeToString(sum.Sum(nil)) != p.sum {
		return errors.New("download: the file is not the expected one (checksum)")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if p.bz2 {
		return unpack(bzip2.NewReader(f), dir, p.place)
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	return unpack(z, dir, p.place)
}

func unpack(r io.Reader, dir string, place func(string) string) error {
	t := tar.NewReader(r)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := place(strings.TrimPrefix(h.Name, "./"))
		if name == "" {
			continue
		}
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unexpected name in the download: %s", h.Name)
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeReg:
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)&0o755|0o600)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, t)
			if err = errors.Join(err, f.Close()); err != nil {
				return err
			}
		case tar.TypeSymlink: // libraries by their short name
			if !filepath.IsLocal(filepath.Join(filepath.Dir(name), h.Linkname)) || filepath.IsAbs(h.Linkname) {
				return fmt.Errorf("unexpected link in the download: %s", h.Name)
			}
			if err := os.Symlink(h.Linkname, path); err != nil {
				return err
			}
		}
	}
}
