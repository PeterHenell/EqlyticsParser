package server

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/PeterHenell/EqlyticsParser/internal/logsearch"
)

// searchFiles returns the files to search for the request's log.
func (s *Server) searchFiles(r *http.Request) ([]string, error) {
	path, err := s.pickLog(r)
	if err != nil {
		return nil, err
	}
	return logsearch.Files(path)
}

// pickLog returns the request's log: the one in ?log=, or the configured one.
// Only the configured log and the logs of the picker can be read, not any
// file on the computer.
func (s *Server) pickLog(r *http.Request) (string, error) {
	cfg := s.Config()
	path := r.URL.Query().Get("log")
	if path == "" {
		path = cfg.LogPath
	}
	if path == "" {
		return "", errNoLog
	}
	if path != cfg.LogPath {
		dir := cfg.LogDir
		if dir == "" && cfg.LogPath != "" {
			dir = filepath.Dir(cfg.LogPath)
		}
		_, logs, err := FindLogs(dir)
		if err != nil {
			return "", err
		}
		known := false
		for _, l := range logs {
			known = known || l.Path == path
		}
		if !known {
			return "", errors.New("not one of your logs: " + path)
		}
	}
	return path, nil
}

var errNoLog = errors.New("no log is set: choose one in Settings")

// logSearchRoutes registers /api/log/*.
func (s *Server) logSearchRoutes(mux *http.ServeMux) {
	handle := func(path string, f func(files []string, r *http.Request) (any, error)) {
		mux.HandleFunc("GET /api/log/"+path, func(w http.ResponseWriter, r *http.Request) {
			files, err := s.searchFiles(r)
			var v any
			if err == nil {
				v, err = f(files, r)
			}
			switch {
			case errors.Is(err, errNoLog):
				httpError(w, http.StatusConflict, err)
			case errors.Is(err, logsearch.ErrNotFound):
				httpError(w, http.StatusNotFound, err)
			case err != nil:
				httpError(w, http.StatusBadRequest, err)
			default:
				writeJSON(w, v)
			}
		})
	}
	handle("search", func(files []string, r *http.Request) (any, error) {
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
		if err != nil {
			limit = 500
		}
		return logsearch.Search(ctx, files, r.URL.Query().Get("q"), limit)
	})
	handle("context", func(files []string, r *http.Request) (any, error) {
		q := r.URL.Query()
		offset, err := strconv.ParseInt(q.Get("offset"), 10, 64)
		if err != nil {
			return nil, errors.New("offset: " + err.Error())
		}
		lines, at, err := logsearch.Context(files, q.Get("file"), offset, 50)
		if err != nil {
			return nil, err
		}
		return map[string]any{"lines": lines, "index": at}, nil
	})
}
