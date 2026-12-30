// Command eqlytics-desktop is Eqlytics in a window of its own, with a tray
// icon. It runs the same local server as "eqlytics serve" and shows its web UI
// in the system's web view, so the browser and AI agents (/mcp) still work
// while it runs.
//
//	eqlytics-desktop [flags]      open the app (see -help)
//	eqlytics-desktop version
//	eqlytics-desktop add-to-menu  Linux: add Eqlytics to the application menu
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/PeterHenell/EqlyticsParser/internal/app"
	"github.com/PeterHenell/EqlyticsParser/internal/buildinfo"
	"github.com/PeterHenell/EqlyticsParser/internal/server"
	"github.com/PeterHenell/EqlyticsParser/internal/update"
)

// appID names the .desktop file, which must match the window's app id for
// Wayland desktops to show the icon.
const appID = "io.github.peterhenell.eqlytics"

//go:embed icon.png
var icon []byte

func main() {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "version", "-version", "--version":
			fmt.Println("eqlytics-desktop", buildinfo.String())
			return
		case "add-to-menu":
			if err := addToMenu(); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			return
		}
	}
	fs := flag.NewFlagSet("eqlytics-desktop", flag.ExitOnError)
	opt := app.Flags(fs)
	fs.Parse(os.Args[1:])
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unknown command %q\n", fs.Arg(0))
		os.Exit(2)
	}
	if err := run(opt); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		showError(err) // started without a terminal, nobody sees stderr
		os.Exit(1)
	}
}

func run(opt *app.Options) error {
	srv, ln, err := app.Open(opt)
	if errors.Is(err, app.ErrRunning) {
		if app.ShowRunning(opt.Addr) {
			return nil
		}
		// "eqlytics serve" runs: show that one. It keeps running afterwards.
		return attach(opt)
	}
	if err != nil {
		return err
	}
	opt.Addr = ln.Addr().String()

	a := newApp(true)
	statePath := filepath.Join(filepath.Dir(opt.Config), "desktop-window.json")
	win := newWindow(a, opt, statePath)
	show := func() {
		win.Show()
		if win.IsMinimised() {
			win.UnMinimise()
		}
		win.Focus()
	}
	srv.ShowWindow = func() { application.InvokeAsync(show) }

	menu := a.NewMenu()
	menu.Add("Open Eqlytics").OnClick(func(*application.Context) { show() })
	menu.Add("Open in the browser").OnClick(func(*application.Context) { app.OpenBrowser(opt.URL()) })
	mute := menu.AddCheckbox("Mute triggers", srv.Muted())
	mute.OnClick(func(c *application.Context) {
		if err := srv.SetMuted(c.IsChecked()); err != nil {
			mute.SetChecked(srv.Muted())
		}
	})
	srv.OnMuted = func(on bool) { application.InvokeAsync(func() { mute.SetChecked(on) }) }
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { a.Quit() })
	a.SystemTray.New().SetIcon(icon).SetMenu(menu).OnClick(show).SetTooltip("Eqlytics")

	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		saveWindow(statePath, win)
		if !srv.Config().QuitOnClose && hasTray() {
			e.Cancel()
			win.Hide()
			return
		}
		go a.Quit()
	})

	// The server and the window end together, whichever is asked first: Quit
	// in the UI and an installed update stop the server, the tray menu and
	// the system stop the window.
	var closing atomic.Bool
	served := make(chan error, 1)
	stopped := make(chan struct{})
	a.OnShutdown(func() {
		closing.Store(true)
		srv.Quit()
		<-stopped // the data is saved
	})
	go func() {
		served <- srv.Serve(context.Background(), ln)
		close(stopped)
		if !closing.Load() {
			a.Quit()
		}
	}()
	runErr := a.Run()
	srv.Quit()
	if err := errors.Join(runErr, <-served); err != nil {
		return err
	}
	if srv.RestartRequested() {
		return update.Restart()
	}
	return nil
}

// attach shows the UI of a server that another process runs, and closes when
// that server is gone for longer than an update restart takes.
func attach(opt *app.Options) error {
	a := newApp(false)
	statePath := filepath.Join(filepath.Dir(opt.Config), "desktop-window.json")
	win := newWindow(a, opt, statePath)
	win.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) { saveWindow(statePath, win) })
	go func() {
		for last := time.Now(); time.Since(last) < 15*time.Second; time.Sleep(time.Second) {
			if app.Running(opt.Addr) {
				last = time.Now()
			}
		}
		a.Quit()
	}()
	return a.Run()
}

func newApp(keepOpen bool) *application.App {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	// For scripts/desktop-test.mjs: WebView2 ignores its own variable
	// (WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS) in this setup.
	var browserArgs []string
	if port := os.Getenv("EQLYTICS_DEBUG_PORT"); port != "" {
		browserArgs = []string{"--remote-debugging-port=" + port}
	}
	return application.New(application.Options{
		Name:        "Eqlytics",
		Description: "EverQuest combat log parser",
		Icon:        icon,
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: keepOpen,
			WebviewUserDataPath:           filepath.Join(cache, "eqlytics", "webview"),
			AdditionalBrowserArgs:         browserArgs,
		},
		Linux: application.LinuxOptions{
			DisableQuitOnLastWindowClosed: keepOpen,
			ApplicationID:                 appID,
		},
	})
}

func newWindow(a *application.App, opt *app.Options, statePath string) *application.WebviewWindow {
	st := loadWindow(statePath)
	o := application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Eqlytics",
		Width:            st.Width,
		Height:           st.Height,
		MinWidth:         minWidth,
		MinHeight:        minHeight,
		URL:              opt.URL() + "?desktop=1",
		BackgroundColour: application.NewRGB(9, 9, 11), // the page's own, so opening does not flash white
	}
	o.Linux.Icon = icon
	if st.Maximised {
		o.StartState = application.WindowStateMaximised
	}
	return a.Window.NewWithOptions(o)
}

// showError shows why the app could not start.
func showError(err error) {
	a := newApp(false)
	a.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Eqlytics could not start",
		Width:            560,
		Height:           260,
		BackgroundColour: application.NewRGB(9, 9, 11),
		HTML: `<body style="background:#09090b;color:#e4e4e7;font:14px system-ui;padding:24px"><h1 style="font-size:18px">Eqlytics could not start</h1><p>` +
			html.EscapeString(err.Error()) + `</p><p style="color:#a1a1aa">Settings file: ` + html.EscapeString(server.DefaultConfigPath()) + `</p></body>`,
	})
	a.Run()
}
