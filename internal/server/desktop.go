package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// projectURL is the only site /api/open opens: the UI links to releases.
const projectURL = "https://github.com/PeterHenell/EqlyticsParser/"

func (s *Server) showWindow(w http.ResponseWriter, r *http.Request) {
	if s.ShowWindow == nil {
		httpError(w, http.StatusNotFound, errors.New("this server has no window"))
		return
	}
	s.ShowWindow()
	writeJSON(w, map[string]bool{"shown": true})
}

func (s *Server) openURL(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		httpError(w, http.StatusBadRequest, err)
		return
	}
	if !strings.HasPrefix(body.URL, projectURL) || s.OpenURL == nil {
		httpError(w, http.StatusBadRequest, errors.New("cannot open this address"))
		return
	}
	s.OpenURL(body.URL)
	writeJSON(w, map[string]bool{"opened": true})
}
