package api

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/firemx/streamytranscoder/internal/jobs"
)

type Server struct {
	manager *jobs.Manager
	token   string
}

func NewServer(manager *jobs.Manager, token string) *Server {
	return &Server{manager: manager, token: token}
}

func (s *Server) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /v1/jobs", s.withAuth(s.startJob))
	mux.HandleFunc("GET /v1/jobs/{id}", s.withAuth(s.getJob))
	mux.HandleFunc("POST /v1/jobs/{id}/stop", s.withAuth(s.stopJob))
	mux.HandleFunc("DELETE /v1/jobs/{id}", s.withAuth(s.stopJob))
	return mux
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.token == "" {
			writeError(w, http.StatusServiceUnavailable, "worker token is not configured")
			return
		}
		auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		legacy := r.Header.Get("X-Streamy-Worker-Token")
		authMatches := subtle.ConstantTimeCompare([]byte(auth), []byte(s.token)) == 1
		legacyMatches := subtle.ConstantTimeCompare([]byte(legacy), []byte(s.token)) == 1
		if !authMatches && !legacyMatches {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r)
	}
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "streamytranscoder"})
}

func (s *Server) startJob(w http.ResponseWriter, r *http.Request) {
	var req jobs.JobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	state, err := s.manager.Start(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, state)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	state, ok := s.manager.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) stopJob(w http.ResponseWriter, r *http.Request) {
	state, ok := s.manager.Stop(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"message": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
