package api

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	dbOK := s.repo.Ping(ctx) == nil
	stOK := s.store.Healthy(ctx) == nil
	if !dbOK || !stOK {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status":  "degraded",
			"version": AppVersion,
			"db":      dbOK,
			"storage": stOK,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": AppVersion,
		"db":      true,
		"storage": true,
	})
}
