package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/app"
	"github.com/PeterHenell/EqlyticsParser/internal/buildinfo"
	"github.com/PeterHenell/EqlyticsParser/internal/update"
)

// serveCmd implements "eqlytics serve".
func serveCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	opt := app.Flags(fs)
	noBrowser := fs.Bool("no-browser", false, "do not open the browser")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if update.Restarted() {
		// The browser tab is already open and reconnects by itself.
		*noBrowser = true
	}
	srv, ln, err := app.Open(opt)
	if errors.Is(err, app.ErrRunning) {
		// A second double-click: show the open one.
		fmt.Fprintf(stdout, "Eqlytics is already running at %s; opening it.\n", opt.URL())
		if !*noBrowser && !app.ShowRunning(opt.Addr) {
			app.OpenBrowser(opt.URL())
		}
		return nil
	}
	if err != nil {
		return err
	}
	url := "http://" + ln.Addr().String() + "/"
	fmt.Fprintf(stdout, "Eqlytics %s is running at %s (settings: %s).\nKeep this window open while you use it. To stop, click Quit in the app, close this window, or press Ctrl-C.\n", buildinfo.String(), url, opt.Config)
	if !*noBrowser {
		go func() {
			time.Sleep(300 * time.Millisecond)
			app.OpenBrowser(url)
		}()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := srv.Serve(ctx, ln); err != nil {
		return err
	}
	if srv.RestartRequested() {
		fmt.Fprintf(stdout, "Updated to %s; restarting.\n", srv.Updates.Status().Latest)
		return update.Restart()
	}
	return nil
}
