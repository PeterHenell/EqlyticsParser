// Package app starts the Eqlytics server for both programs: eqlytics serve
// (web UI in the browser) and eqlytics-desktop (the same UI in a window).
package app

import (
	"errors"
	"flag"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/server"
	"github.com/PeterHenell/EqlyticsParser/internal/update"
)

// ErrRunning means another Eqlytics already serves the address.
var ErrRunning = errors.New("Eqlytics is already running")

// Options are the flags both programs take.
type Options struct {
	Addr, Config, Log, Data, Replay string
	Speed                           float64
}

// Flags registers the flags on fs.
func Flags(fs *flag.FlagSet) *Options {
	o := &Options{}
	fs.StringVar(&o.Addr, "addr", "127.0.0.1:7070", "listen address (loopback only)")
	fs.StringVar(&o.Config, "config", server.DefaultConfigPath(), "settings file")
	fs.StringVar(&o.Log, "log", "", "log file to follow now (saved to the settings)")
	fs.StringVar(&o.Data, "data", "", "Parquet data folder (saved to the settings)")
	fs.StringVar(&o.Replay, "replay", "", "replay this old log as if it were live (nothing is saved)")
	fs.Float64Var(&o.Speed, "speed", 1, "replay speed, e.g. 10 for ten times real time")
	return o
}

// URL is the address of the web UI.
func (o *Options) URL() string { return "http://" + o.Addr + "/" }

// Open saves the settings given as flags, creates the server and claims its
// address. It returns ErrRunning when another Eqlytics has the address.
func Open(o *Options) (*server.Server, net.Listener, error) {
	cfg, err := server.LoadConfig(o.Config)
	if err != nil {
		return nil, nil, err
	}
	if o.Log != "" || o.Data != "" {
		if o.Log != "" {
			cfg.LogPath, cfg.AutoStart = o.Log, true
		}
		if o.Data != "" {
			cfg.DataDir = o.Data
		}
		if err := cfg.Validate(); err != nil {
			return nil, nil, err
		}
		if err := server.SaveConfig(o.Config, cfg); err != nil {
			return nil, nil, err
		}
	}
	srv, err := server.New(o.Config)
	if err != nil {
		return nil, nil, err
	}
	if o.Replay != "" {
		srv.ReplayOnStart = &server.ReplayRequest{LogPath: o.Replay, Speed: o.Speed}
	}
	srv.CheckForUpdates = true
	srv.OpenURL = OpenBrowser
	go update.Cleanup()
	ln, err := server.Listen(o.Addr)
	// After an update the old process may hold the port for a moment.
	for i := 0; err != nil && update.Restarted() && i < 40; i++ {
		time.Sleep(250 * time.Millisecond)
		ln, err = server.Listen(o.Addr)
	}
	if err != nil {
		if Running(o.Addr) {
			err = ErrRunning
		}
		return nil, nil, err
	}
	return srv, ln, nil
}

// OpenBrowser opens url in the system's web browser.
func OpenBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

var client = http.Client{Timeout: time.Second}

// Running reports whether an Eqlytics server answers on addr.
func Running(addr string) bool {
	res, err := client.Get("http://" + addr + "/api/version")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

// ShowRunning brings the window of the desktop app serving addr to the front.
// It reports false when that server has no window.
func ShowRunning(addr string) bool {
	res, err := client.Post("http://"+addr+"/api/desktop/show", "application/json", nil)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}
