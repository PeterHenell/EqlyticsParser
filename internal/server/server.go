// Package server is the local HTTP server behind "eqlytics serve":
//
//	GET  /api/status        tail state, log, line rate
//	GET  /api/config        settings
//	PUT  /api/config        change settings (JSON body), saved to disk
//	GET  /api/logs?dir=     eqlog_*.txt files in dir (default: detected EverQuest\Logs)
//	POST /api/tail/start    follow the configured log (optional JSON {"log_path": ...})
//	POST /api/tail/stop
//	GET  /api/live          Server-Sent Events: live.Snapshot once per second
//	GET  /                  minimal status page (the real UI comes in phase 5)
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
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/live"
)

//go:embed static
var static embed.FS

// Server holds settings, the tailer and the SSE hub.
type Server struct {
	ConfigPath string

	mu     sync.Mutex
	cfg    Config
	tailer *Tailer
	hub    *live.Hub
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
	s := &Server{ConfigPath: configPath, cfg: cfg, tailer: NewTailer()}
	s.hub = live.NewHub(func() any { return s.snapshot() })
	return s, nil
}

func (s *Server) snapshot() LiveSnapshot {
	return LiveSnapshot{Snapshot: s.tailer.Aggregator().Snapshot(), Status: s.tailer.tick()}
}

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
	mux.HandleFunc("POST /api/tail/start", s.startTail)
	mux.HandleFunc("POST /api/tail/stop", func(w http.ResponseWriter, r *http.Request) {
		s.tailer.Stop()
		writeJSON(w, s.tailer.Status())
	})
	mux.Handle("GET /api/live", s.hub)
	mux.Handle("GET /", http.FileServer(mustSub(static, "static")))
	return guard(mux)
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

func (s *Server) startTail(w http.ResponseWriter, r *http.Request) {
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
	if err := s.tailer.Start(cfg); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.tailer.Status())
}

// Serve listens on addr (must be a loopback address) until ctx is done,
// then stops the tail (flushing data) and shuts down.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	hubCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go s.hub.Run(hubCtx)
	if s.Config().AutoStart && s.Config().LogPath != "" {
		s.tailer.Start(s.Config()) // errors show in the status
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		s.tailer.Stop()
		return err
	case <-ctx.Done():
	}
	s.tailer.Stop()
	shutCtx, c2 := context.WithTimeout(context.Background(), 3*time.Second)
	defer c2()
	srv.Shutdown(shutCtx) // SSE streams end with their request contexts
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
