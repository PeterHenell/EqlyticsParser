package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/source"
)

const (
	archiveCheckEvery = 30 * time.Second
	// archiveRetryAfter spaces out automatic tries when the log cannot be
	// moved, since each one interrupts following for a few seconds.
	archiveRetryAfter = 10 * time.Minute
)

// archiver holds the outcome of archiving work done in the background.
type archiver struct {
	kick chan struct{} // look now instead of at the next check

	mu      sync.Mutex
	err     string
	retryAt time.Time
}

func (a *archiver) set(err error, retryAt time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.err, a.retryAt = "", retryAt
	if err != nil {
		a.err = err.Error()
	}
}

func (a *archiver) poke() {
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

// runArchiver archives a log that has grown past the limit in the settings
// and compresses archives the game has let go of.
func (s *Server) runArchiver(ctx context.Context) {
	tick := time.NewTicker(archiveCheckEvery)
	defer tick.Stop()
	for {
		s.archiveIfLarge()
		var soon <-chan time.Time
		if s.compressArchives(ctx) {
			soon = time.After(2 * time.Second)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-soon:
		case <-s.archiver.kick:
		}
	}
}

func (s *Server) archiveIfLarge() {
	cfg := s.Config()
	st := s.tailer.Status()
	if cfg.ArchiveMB <= 0 || st.Replay != nil || st.LogPath != cfg.LogPath || !st.CaughtUp || st.State != "tailing" {
		return
	}
	s.archiver.mu.Lock()
	wait := time.Now().Before(s.archiver.retryAt)
	s.archiver.mu.Unlock()
	fi, err := os.Stat(cfg.LogPath)
	if wait || err != nil || fi.Size() < int64(cfg.ArchiveMB)<<20 {
		return
	}
	_, err = s.tailer.Archive(cfg)
	switch {
	case errors.Is(err, errNotNow): // next check
	case err != nil:
		s.archiver.set(err, time.Now().Add(archiveRetryAfter))
	default:
		s.archiver.set(nil, time.Time{})
	}
}

// compressArchives reports whether to try again soon, because an archive
// may still be read by the run that is starting.
func (s *Server) compressArchives(ctx context.Context) (again bool) {
	cfg := s.Config()
	arcs, err := source.Archives(cfg.LogPath)
	if err != nil {
		return false
	}
	for _, a := range arcs {
		if ctx.Err() != nil {
			return false
		}
		if a.Compressed {
			continue
		}
		err := s.tailer.Compress(cfg, a.Path)
		if errors.Is(err, errNotNow) {
			again = true
		} else if err != nil {
			s.archiver.set(err, time.Time{})
		}
	}
	return again
}

// ArchiveInfo is what /api/archives sends.
type ArchiveInfo struct {
	LogPath  string           `json:"log_path"`
	LogSize  int64            `json:"log_size"`
	Dir      string           `json:"dir"`
	Archives []source.Archive `json:"archives"` // oldest first
	Error    string           `json:"error,omitempty"`
}

func (s *Server) archiveInfo() (ArchiveInfo, error) {
	cfg := s.Config()
	info := ArchiveInfo{LogPath: cfg.LogPath, Archives: []source.Archive{}}
	if cfg.LogPath == "" {
		return info, nil
	}
	info.Dir = filepath.Join(filepath.Dir(cfg.LogPath), source.ArchiveDirName)
	if fi, err := os.Stat(cfg.LogPath); err == nil {
		info.LogSize = fi.Size()
	}
	arcs, err := source.Archives(cfg.LogPath)
	if arcs != nil {
		info.Archives = arcs
	}
	s.archiver.mu.Lock()
	info.Error = s.archiver.err
	s.archiver.mu.Unlock()
	return info, err
}

func (s *Server) listArchives(w http.ResponseWriter, r *http.Request) {
	info, err := s.archiveInfo()
	if err != nil {
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, info)
}

func (s *Server) archiveNow(w http.ResponseWriter, r *http.Request) {
	// Moves the user's file: same custom-header guard as /api/shutdown.
	if r.Header.Get("X-Eqlytics-Archive") == "" {
		http.Error(w, "missing X-Eqlytics-Archive header", http.StatusForbidden)
		return
	}
	cfg := s.Config()
	if cfg.LogPath == "" {
		httpError(w, http.StatusBadRequest, errors.New("no log file configured"))
		return
	}
	if _, err := s.tailer.Archive(cfg); err != nil {
		httpError(w, http.StatusConflict, err)
		return
	}
	s.archiver.set(nil, time.Time{})
	s.archiver.poke()
	s.listArchives(w, r)
}
