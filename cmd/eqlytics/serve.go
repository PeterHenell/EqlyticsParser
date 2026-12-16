package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/buildinfo"
	"github.com/PeterHenell/EqlyticsParser/internal/server"
)

// serveCmd implements "eqlytics serve".
func serveCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", "127.0.0.1:7070", "listen address (loopback only)")
	configPath := fs.String("config", server.DefaultConfigPath(), "settings file")
	logPath := fs.String("log", "", "log file to follow now (saved to the settings)")
	data := fs.String("data", "", "Parquet data folder (saved to the settings)")
	replayPath := fs.String("replay", "", "replay this old log as if it were live (nothing is saved)")
	speed := fs.Float64("speed", 1, "replay speed, e.g. 10 for ten times real time")
	noBrowser := fs.Bool("no-browser", false, "do not open the browser")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := server.LoadConfig(*configPath)
	if err != nil {
		return err
	}
	if *logPath != "" || *data != "" {
		if *logPath != "" {
			cfg.LogPath, cfg.AutoStart = *logPath, true
		}
		if *data != "" {
			cfg.DataDir = *data
		}
		if err := cfg.Validate(); err != nil {
			return err
		}
		if err := server.SaveConfig(*configPath, cfg); err != nil {
			return err
		}
	}
	srv, err := server.New(*configPath)
	if err != nil {
		return err
	}
	if *replayPath != "" {
		srv.ReplayOnStart = &server.ReplayRequest{LogPath: *replayPath, Speed: *speed}
	}
	ln, err := server.Listen(*addr)
	if err != nil {
		// Already running (a second double-click): show the open one.
		if running(*addr) {
			url := "http://" + *addr + "/"
			fmt.Fprintf(stdout, "Eqlytics is already running at %s; opening it.\n", url)
			if !*noBrowser {
				openBrowser(url)
			}
			return nil
		}
		return err
	}
	url := "http://" + ln.Addr().String() + "/"
	fmt.Fprintf(stdout, "Eqlytics %s is running at %s (settings: %s).\nKeep this window open while you use it. To stop, click Quit in the app, close this window, or press Ctrl-C.\n", buildinfo.String(), url, *configPath)
	if !*noBrowser {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowser(url)
		}()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return srv.Serve(ctx, ln)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// running reports whether an Eqlytics server already answers on addr.
func running(addr string) bool {
	c := http.Client{Timeout: time.Second}
	res, err := c.Get("http://" + addr + "/api/version")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}
