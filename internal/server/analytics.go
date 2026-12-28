package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PeterHenell/EqlyticsParser/internal/analytics"
	"github.com/PeterHenell/EqlyticsParser/internal/store/duck"
	"github.com/PeterHenell/EqlyticsParser/internal/store/parquet"
)

// queryTimeout bounds one analytics request.
const queryTimeout = 30 * time.Second

// errNoData means no data folder is configured.
var errNoData = errors.New("no data folder is set: choose one in Settings, then follow or import a log")

// analyticsDB opens DuckDB over the configured data folder once, and again
// when the folder changes.
type analyticsDB struct {
	mu  sync.Mutex
	dir string
	db  *duck.DB
}

func (a *analyticsDB) service(dir string) (*analytics.Service, error) {
	if dir == "" {
		return nil, errNoData
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.db == nil || a.dir != dir {
		if a.db != nil {
			a.db.Close()
			a.db = nil
		}
		db, err := duck.Open(dir)
		if err != nil {
			return nil, err
		}
		a.db, a.dir = db, dir
	}
	return &analytics.Service{DB: a.db}, nil
}

func (a *analyticsDB) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.db != nil {
		a.db.Close()
		a.db = nil
	}
}

func filterFrom(r *http.Request) analytics.Filter {
	q := r.URL.Query()
	minDur, _ := strconv.ParseInt(q.Get("min_duration"), 10, 64)
	return analytics.Filter{Character: q.Get("character"), Server: q.Get("server"), From: q.Get("from"),
		To: q.Get("to"), Enemy: q.Get("enemy"), MinDuration: minDur}
}

// analyticsRoutes registers /api/analytics/*.
func (s *Server) analyticsRoutes(mux *http.ServeMux) {
	handle := func(method, path string, f func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error)) {
		mux.HandleFunc(method+" /api/analytics/"+path, func(w http.ResponseWriter, r *http.Request) {
			svc, err := s.analytics.service(s.Config().DataDir)
			if err != nil {
				code := http.StatusInternalServerError
				if errors.Is(err, errNoData) {
					code = http.StatusConflict
				}
				httpError(w, code, err)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
			defer cancel()
			v, err := f(ctx, svc, r)
			switch {
			case errors.Is(err, analytics.ErrNotFound):
				httpError(w, http.StatusNotFound, err)
			case err != nil:
				httpError(w, http.StatusBadRequest, err)
			default:
				writeJSON(w, v)
			}
		})
	}
	handle("GET", "overview", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		return svc.Overview(ctx)
	})
	handle("GET", "encounters", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		return svc.Encounters(ctx, filterFrom(r), limit, offset)
	})
	handle("GET", "encounter", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if err != nil {
			return nil, errors.New("id: " + err.Error())
		}
		return svc.Encounter(ctx, r.URL.Query().Get("log_id"), id)
	})
	handle("PUT", "encounter/name", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		var body struct {
			LogID string `json:"log_id"`
			ID    int64  `json:"id"`
			Name  string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&body); err != nil {
			return nil, err
		}
		return svc.Rename(ctx, body.LogID, body.ID, body.Name)
	})
	handle("POST", "encounters/merge", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		var body struct {
			Encounters []parquet.EncounterRef `json:"encounters"`
			Name       string                 `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			return nil, err
		}
		return svc.Merge(ctx, body.Encounters, body.Name)
	})
	handle("GET", "encounter/activity", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if err != nil {
			return nil, errors.New("id: " + err.Error())
		}
		return svc.Activity(ctx, r.URL.Query().Get("log_id"), id)
	})
	handle("POST", "encounter/trim", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		var body struct {
			LogID string `json:"log_id"`
			ID    int64  `json:"id"`
			From  int64  `json:"from_s"`
			To    int64  `json:"to_s"`
			Name  string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&body); err != nil {
			return nil, err
		}
		return svc.Trim(ctx, body.LogID, body.ID, body.From, body.To, body.Name)
	})
	handle("GET", "actors", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		return svc.Actors(ctx, filterFrom(r))
	})
	handle("GET", "trend", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		return svc.Trend(ctx, filterFrom(r), r.URL.Query().Get("actor"))
	})
	handle("GET", "coverage", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		return svc.Coverage(ctx, filterFrom(r))
	})
	handle("GET", "loot", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		q := r.URL.Query()
		return svc.Loot(ctx, analytics.LootFilter{Character: q.Get("character"), Server: q.Get("server"), From: q.Get("from"),
			To: q.Get("to"), Search: strings.TrimSpace(q.Get("search")), Everyone: q.Get("everyone") == "1"})
	})
	handle("POST", "sql", func(ctx context.Context, svc *analytics.Service, r *http.Request) (any, error) {
		var body struct {
			SQL string `json:"sql"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			return nil, err
		}
		return svc.Console(ctx, body.SQL)
	})
}
