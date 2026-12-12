// Package server wires HTTP routes to the dashboard builder.
package server

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"sredashboard/internal/dashboard"
)

// Server serves the API and, optionally, the built frontend.
type Server struct {
	dash      *dashboard.Builder
	now       func() time.Time
	live      bool
	staticDir string
}

// New creates a server. A non-nil clock freezes "now" for reproducible
// output; otherwise the wall clock is used, truncated to resolution so
// values are stable between polls.
func New(dash *dashboard.Builder, clock *time.Time, resolution time.Duration, staticDir string) *Server {
	s := &Server{dash: dash, staticDir: staticDir, live: clock == nil}
	if clock != nil {
		frozen := *clock
		s.now = func() time.Time { return frozen }
	} else {
		s.now = func() time.Time { return time.Now().UTC().Truncate(resolution) }
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/dashboard", s.dashboard)
	if s.staticDir != "" {
		mux.Handle("/", spa(s.staticDir))
	}
	return mux
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// dashboard returns the full view for ?range= (Go duration; default 1h, or
// the scenario's range).
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	rng := s.dash.DefaultRange()
	if raw := r.URL.Query().Get("range"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Minute || d > 7*24*time.Hour {
			writeError(w, http.StatusBadRequest, "range must be a duration between 1m and 168h")
			return
		}
		rng = d
	}
	v, err := s.dash.Build(s.now(), rng, s.live)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// spa serves files from dir, falling back to index.html for unknown paths so
// client-side routes work on refresh.
func spa(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if _, err := os.Stat(path); err != nil {
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		fs.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
