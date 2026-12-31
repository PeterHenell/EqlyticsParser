// Package server is the local HTTP server behind "eqlytics serve":
//
//	GET  /api/status        tail state, log, line rate
//	GET  /api/config        settings
//	PUT  /api/config        change settings (JSON body), saved to disk
//	POST /api/config/import apply the old app's settings.json ({"path": ...})
//	GET  /api/version       build version
//	GET  /api/parsers       the log formats a user can pick (Settings)
//	GET  /api/logs?dir=     eqlog_*.txt files in dir (default: detected EverQuest\Logs)
//	POST /api/tail/start    follow the configured log (optional JSON {"log_path": ...})
//	POST /api/tail/reparse  delete the stored data of the configured log (or
//	                        JSON {"log_path"}) and follow it again from line
//	                        1; needs the X-Eqlytics-Reparse header
//	POST /api/tail/stop
//	GET  /api/archives      size and archives of the configured log
//	POST /api/archive       move the configured log into its archive folder so
//	                        the game starts a new one; needs the
//	                        X-Eqlytics-Archive header
//	POST /api/replay/start  replay an old log as if live (JSON {"log_path", "speed"})
//	POST /api/shutdown      stop following (flushing data) and exit; needs
//	                        the X-Eqlytics-Quit header, which other sites
//	                        cannot send without a CORS preflight
//	GET  /api/update        update check result (current/latest version)
//	POST /api/update/check  check GitHub for a newer release now
//	POST /api/update/install download, verify and install the latest release,
//	                        then restart; needs the X-Eqlytics-Update header
//	GET  /api/triggers/status  the running triggers and timers, and what
//	                        fired last
//	GET  /api/triggers      the library, each character's switches and sound
//	                        files; POST /api/triggers/{save,folder,move,
//	                        delete,switch,copy-switches,import,
//	                        starter,sound}
//	                        change it and answer the same
//	POST /api/triggers/export  save a pack to the Downloads folder ({"id"})
//	POST /api/triggers/line, /preview  test a trigger on one line; preview
//	                        also shows and plays it
//	POST /api/triggers/test run a trigger over a log and its archives (?log=)
//	GET  /api/overlays      where overlays go, volume and voice, and the
//	                        monitors; PUT changes the settings
//	POST /api/overlays/test show or play an example ({"what", "name", "text"})
//	POST /api/speech/download  Linux: download the Piper voice
//	POST /api/desktop/show  bring the desktop window to the front; 404 when
//	                        this server has no window (eqlytics serve)
//	POST /api/open          open a page of the project on GitHub ({"url"}) in
//	                        the system browser, for links in the desktop window
//	GET  /api/live          Server-Sent Events: live.Snapshot once per second
//	GET  /api/analytics/{overview,encounters,encounter,actors,trend,coverage}
//	                        predefined DuckDB queries over the data folder
//	PUT  /api/analytics/encounter/name    rename ({"log_id", "id", "name"}):
//	                        writes a copy of the encounter's rows under the
//	                        name; a copy is renamed in place
//	POST /api/analytics/encounters/merge  copy several encounters into one
//	                        ({"encounters": [{"log_id", "id"}], "name"})
//	GET  /api/analytics/encounter/activity  damage per second, for trimming
//	POST /api/analytics/encounter/trim  copy the seconds from_s (included)
//	                        to to_s (not included) of an encounter into a new
//	                        one ({"log_id", "id", "from_s", "to_s", "name"})
//	POST /api/analytics/sql the SQL console: one read-only SELECT ({"sql"})
//	GET  /api/log/search    lines of the log and its archives with every word
//	                        of ?q=, newest first (?log=, ?limit=)
//	GET  /api/log/context   the lines around a match (?log=, ?file=, ?offset=)
//	/mcp                    MCP server (streamable HTTP) with the analytics
//	                        tools and live_snapshot, for AI agents
//	GET  /                  the web UI (web/, built into web/dist), or a
//	                        minimal fallback page when the UI was not built
//
// It binds to 127.0.0.1 only and rejects requests whose Host or Origin is
// not local, so other web pages cannot drive it.
package server

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/buildinfo"
	"github.com/PeterHenell/EqlyticsParser/internal/live"
	"github.com/PeterHenell/EqlyticsParser/internal/parser"
	"github.com/PeterHenell/EqlyticsParser/internal/update"
)

//go:embed static
var static embed.FS

// The built UI (npm run build in web/). Only .gitkeep is committed.
//
//go:embed all:web/dist
var webDist embed.FS

// ReplayRequest asks for a replay of an old log.
type ReplayRequest struct {
	LogPath string  `json:"log_path"`
	Speed   float64 `json:"speed"`
}

// Server holds settings, the tailer and the SSE hub.
type Server struct {
	ConfigPath string
	// ReplayOnStart, when set, makes Serve start this replay instead of
	// the configured tail.
	ReplayOnStart *ReplayRequest
	// CheckForUpdates makes Serve check GitHub for a new release at start
	// and every hour.
	CheckForUpdates bool
	// Updates checks for and installs new releases.
	Updates *update.Updater

	// ShowWindow, when set, brings the desktop window to the front.
	ShowWindow func()
	// OnMuted, when set, is told when the mute switch changes in the UI.
	OnMuted func(on bool)
	// OpenURL opens a page in the system browser (nil = not supported).
	OpenURL func(url string)

	restart   atomic.Bool
	mu        sync.Mutex
	cfg       Config
	tailer    *Tailer
	archiver  archiver
	hub       *live.Hub
	triggers  *triggerRunner
	analytics analyticsDB
	quit      chan struct{}
	quitOnce  sync.Once
}

// LiveSnapshot is what /api/live sends.
type LiveSnapshot struct {
	live.Snapshot
	Status Status `json:"status"`
}

// New loads settings from configPath.
func New(configPath string) (*Server, error) {
	cfg, err := LoadConfig(configPath)
	if err != nil {
		return nil, err
	}
	s := &Server{ConfigPath: configPath, cfg: cfg, tailer: NewTailer(), archiver: archiver{kick: make(chan struct{}, 1)}, quit: make(chan struct{}), Updates: update.New(buildinfo.Version)}
	s.triggers = newTriggerRunner(filepath.Dir(configPath))
	s.hub = live.NewHub(func() any { return s.snapshot() })
	return s, nil
}

func (s *Server) snapshot() LiveSnapshot {
	return LiveSnapshot{Snapshot: s.tailer.Aggregator().Snapshot(), Status: s.tailer.tick()}
}

// Quit asks Serve to stop, as Ctrl-C would. Safe to call more than once.
func (s *Server) Quit() { s.quitOnce.Do(func() { close(s.quit) }) }

// RestartRequested reports whether Serve stopped because an update was
// installed; the caller should then run the new binary.
func (s *Server) RestartRequested() bool { return s.restart.Load() }

// Tailer exposes the tailer (tests, CLI flags).
func (s *Server) Tailer() *Tailer { return s.tailer }

// Config returns the current settings.
func (s *Server) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.tailer.Status()) })
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Config()) })
	mux.HandleFunc("PUT /api/config", s.putConfig)
	mux.HandleFunc("POST /api/config/import", s.importConfig)
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"version": buildinfo.String()})
	})
	mux.HandleFunc("GET /api/parsers", func(w http.ResponseWriter, r *http.Request) {
		type info struct {
			ID          string   `json:"id"`
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Servers     []string `json:"servers"`
		}
		out := []info{}
		for _, p := range parser.Parsers() {
			out = append(out, info{p.ID, p.Name, p.Description, append([]string{}, p.Servers...)})
		}
		writeJSON(w, out)
	})
	mux.HandleFunc("GET /api/logs", func(w http.ResponseWriter, r *http.Request) {
		dir := r.URL.Query().Get("dir")
		if dir == "" {
			dir = s.Config().LogDir
		}
		d, logs, err := FindLogs(dir)
		if err != nil {
			httpError(w, http.StatusBadRequest, err)
			return
		}
		if logs == nil {
			logs = []LogFile{}
		}
		writeJSON(w, map[string]any{"dir": d, "logs": logs})
	})
	mux.HandleFunc("POST /api/tail/start", func(w http.ResponseWriter, r *http.Request) { s.startTail(w, r, false) })
	mux.HandleFunc("POST /api/tail/reparse", func(w http.ResponseWriter, r *http.Request) {
		// Deletes data: same custom-header guard as /api/shutdown.
		if r.Header.Get("X-Eqlytics-Reparse") == "" {
			http.Error(w, "missing X-Eqlytics-Reparse header", http.StatusForbidden)
			return
		}
		s.startTail(w, r, true)
	})
	mux.HandleFunc("POST /api/tail/stop", func(w http.ResponseWriter, r *http.Request) {
		s.tailer.Stop()
		writeJSON(w, s.tailer.Status())
	})
	mux.HandleFunc("GET /api/archives", s.listArchives)
	mux.HandleFunc("POST /api/archive", s.archiveNow)
	mux.HandleFunc("POST /api/replay/start", s.startReplay)
	mux.HandleFunc("POST /api/shutdown", func(w http.ResponseWriter, r *http.Request) {
		// A custom header: a cross-site form or fetch cannot set it
		// without a preflight, which this server never answers.
		if r.Header.Get("X-Eqlytics-Quit") == "" {
			http.Error(w, "missing X-Eqlytics-Quit header", http.StatusForbidden)
			return
		}
		writeJSON(w, map[string]bool{"stopping": true})
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		s.Quit()
	})
	mux.HandleFunc("GET /api/update", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Updates.Status()) })
	mux.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, s.Updates.CheckManual(r.Context()))
	})
	mux.HandleFunc("POST /api/update/install", s.installUpdate)
	s.triggerRoutes(mux)
	mux.HandleFunc("GET /api/overlays", s.getAlerts)
	mux.HandleFunc("PUT /api/overlays", s.putAlerts)
	mux.HandleFunc("POST /api/overlays/test", s.testAlerts)
	mux.HandleFunc("POST /api/speech/download", s.downloadVoice)
	mux.HandleFunc("POST /api/desktop/show", s.showWindow)
	mux.HandleFunc("POST /api/open", s.openURL)
	s.analyticsRoutes(mux)
	s.logSearchRoutes(mux)
	mcpH := s.mcpHandler()
	for _, m := range []string{"GET", "POST", "DELETE"} {
		mux.Handle(m+" /mcp", mcpH)
	}
	mux.Handle("GET /api/live", s.hub)
	mux.Handle("GET /", uiHandler())
	return guard(mux)
}

// installUpdate installs the latest release and, once the answer is sent,
// stops the server so the caller can restart into the new binary.
func (s *Server) installUpdate(w http.ResponseWriter, r *http.Request) {
	// Same guard as /api/shutdown: other sites cannot set a custom header
	// without a preflight.
	if r.Header.Get("X-Eqlytics-Update") == "" {
		http.Error(w, "missing X-Eqlytics-Update header", http.StatusForbidden)
		return
	}
	// Leaving the page should not abort a half-written binary swap.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
	defer cancel()
	v, err := s.Updates.Install(ctx)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]any{"version": v, "restarting": true})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	s.restart.Store(true)
	s.Quit()
}

// uiHandler serves the built UI, or the fallback page when there is none.
// Hashed assets are cached for a long time; index.html is always revalidated.
func uiHandler() http.Handler {
	if _, err := fs.Stat(webDist, "web/dist/index.html"); err != nil {
		return http.FileServer(mustSub(static, "static"))
	}
	files := http.FileServer(mustSub(webDist, "web/dist"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

func (s *Server) startReplay(w http.ResponseWriter, r *http.Request) {
	var req ReplayRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	if req.Speed == 0 {
		req.Speed = 1
	}
	if err := s.tailer.StartReplay(s.Config(), req.LogPath, req.Speed); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.tailer.Status())
}

func mustSub(fsys embed.FS, dir string) http.FileSystem {
	sub, err := fsSub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

// guard rejects non-local Host headers (DNS rebinding) and cross-site
// writes (a page on another origin posting to localhost).
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLocalHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && r.Method != http.MethodGet {
			if !isLocalOrigin(o) {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) putConfig(w http.ResponseWriter, r *http.Request) {
	var c Config
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&c); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	c.defaults()
	if err := c.Validate(); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	if err := SaveConfig(s.ConfigPath, c); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	s.mu.Lock()
	s.cfg = c
	s.mu.Unlock()
	writeJSON(w, c)
}

// importConfig applies the old C# app's settings.json ({"path": ...}) and
// saves the result.
func (s *Server) importConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	c, err := ImportLegacySettings(body.Path, s.Config())
	if err == nil {
		err = c.Validate()
	}
	if err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	if err := SaveConfig(s.ConfigPath, c); err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	s.mu.Lock()
	s.cfg = c
	s.mu.Unlock()
	writeJSON(w, c)
}

func (s *Server) startTail(w http.ResponseWriter, r *http.Request, reparse bool) {
	var body struct {
		LogPath string `json:"log_path"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			httpError(w, http.StatusBadRequest, err)
			return
		}
	}
	cfg := s.Config()
	if body.LogPath != "" && body.LogPath != cfg.LogPath {
		cfg.LogPath = body.LogPath
		if err := cfg.Validate(); err != nil {
			httpError(w, http.StatusBadRequest, err)
			return
		}
		if err := SaveConfig(s.ConfigPath, cfg); err != nil {
			httpError(w, http.StatusInternalServerError, err)
			return
		}
		s.mu.Lock()
		s.cfg = cfg
		s.mu.Unlock()
	}
	start := s.tailer.Start
	if reparse {
		start = s.tailer.Reparse
	}
	if err := start(cfg); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.tailer.Status())
}

// Serve listens on addr (must be a loopback address) until ctx is done or
// Quit is called, then stops the tail (flushing data) and shuts down.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	hubCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go s.hub.Run(hubCtx)
	archiverDone := make(chan struct{})
	go func() { defer close(archiverDone); s.runArchiver(hubCtx) }()
	triggersDone := make(chan struct{})
	go func() { defer close(triggersDone); s.runTriggers(hubCtx) }()
	alertsDone := make(chan struct{})
	go func() { defer close(alertsDone); s.triggers.alerts.run(hubCtx) }()
	defer func() {
		cancel()
		<-archiverDone
		<-triggersDone
		<-alertsDone
		s.tailer.Stop() // in case they just started it again
	}()
	if s.CheckForUpdates {
		go s.Updates.Run(hubCtx)
	}
	if rr := s.ReplayOnStart; rr != nil {
		s.tailer.StartReplay(s.Config(), rr.LogPath, rr.Speed) // errors show in the status
	} else if s.Config().AutoStart && s.Config().LogPath != "" {
		s.tailer.Start(s.Config()) // errors show in the status
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// Request contexts end with hubCtx, so open live streams close
		// at once on shutdown instead of holding it up.
		BaseContext: func(net.Listener) context.Context { return hubCtx },
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		s.tailer.Stop()
		return err
	case <-ctx.Done():
	case <-s.quit:
	}
	cancel() // ends the hub and the live streams
	s.tailer.Stop()
	defer s.analytics.close()
	shutCtx, c2 := context.WithTimeout(context.Background(), 3*time.Second)
	defer c2()
	srv.Shutdown(shutCtx)
	return nil
}

// Listen opens a loopback listener; non-loopback addresses are refused.
func Listen(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, errors.New("serve: only loopback addresses are allowed (e.g. 127.0.0.1:7070)")
	}
	return net.Listen("tcp", addr)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func httpError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
