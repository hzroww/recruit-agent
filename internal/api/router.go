package api

import (
	"net/http"

	"muilAgent/internal/orchestrator"
)

// NewRouter creates an http.Handler with all API routes registered.
// It uses Go 1.22+ pattern routing for method-based dispatch.
func NewRouter(orch *orchestrator.Orchestrator) http.Handler {
	h := NewHandler(orch)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/evaluate", h.Evaluate)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	return mux
}
