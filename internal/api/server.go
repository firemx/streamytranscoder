package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/firemx/streamytranscoder/internal/jobs"
)

type Server struct {
	manager *jobs.Manager
}

func NewServer(manager *jobs.Manager) *Server {
	return &Server{manager: manager}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v1/capabilities", s.capabilities)
	mux.HandleFunc("GET /v1/jobs", s.listJobs)
	mux.HandleFunc("POST /v1/jobs", s.startJob)
	mux.HandleFunc("GET /v1/jobs/", s.getJob)
	mux.HandleFunc("POST /v1/jobs/", s.jobAction)
	return withJSON(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "streamytranscoder"})
}

func (s *Server) capabilities(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"outputs":      []string{"rtmp", "srt", "rist"},
		"excluded":     []string{"multicast", "udp", "rtp", "nic-binding"},
		"videoCodecs":  []string{"copy", "libsvtav1", "libvpx-vp9", "libx264", "libx265", "mpeg2video"},
		"audioCodecs":  []string{"copy", "aac", "libmp3lame", "libopus", "mp2"},
		"bitrateModes": []string{"copy", "cbr", "vbr"},
		"filters":      []string{"deinterlace", "scale", "loudnorm", "logoOverlay"},
		"logoOverlay": map[string]any{
			"positions": map[string]any{
				"top-left":  map[string]int{"x": 140, "y": 140, "size": 140},
				"top-right": map[string]int{"x": 1640, "y": 140, "size": 140},
			},
		},
		"remoteReady": true,
		"serviceRole": "remapped-output-worker",
	})
}

func (s *Server) listJobs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": s.manager.List()})
}

func (s *Server) startJob(w http.ResponseWriter, r *http.Request) {
	var req jobs.JobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"message": "invalid json"})
		return
	}
	status, err := s.manager.Start(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, status)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/v1/jobs/"), "/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "not found"})
		return
	}
	status, ok := s.manager.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "job not found"})
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) jobAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/v1/jobs/"), "/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[1] != "stop" {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "not found"})
		return
	}
	if err := s.manager.Stop(parts[0]); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func withJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
