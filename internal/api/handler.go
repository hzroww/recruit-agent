package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"muilAgent/internal/model"
	"muilAgent/internal/orchestrator"
)

// Handler serves the HTTP API for candidate evaluation.
type Handler struct {
	orch *orchestrator.Orchestrator
}

// NewHandler creates a Handler backed by the given Orchestrator.
func NewHandler(orch *orchestrator.Orchestrator) *Handler {
	return &Handler{orch: orch}
}

// Evaluate handles POST /api/v1/evaluate. It validates the request, runs the
// orchestrator with a 5-minute timeout, and returns the ranked report as JSON.
func (h *Handler) Evaluate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "only POST is allowed")
		return
	}

	var req model.EvaluateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	// Input validation
	if req.Job.Description == "" {
		writeError(w, http.StatusBadRequest, "job description is required")
		return
	}
	if len(req.Candidates) == 0 {
		writeError(w, http.StatusBadRequest, "at least one candidate is required")
		return
	}
	for i, c := range req.Candidates {
		if c.Name == "" || c.ResumeText == "" {
			writeError(w, http.StatusBadRequest,
				fmt.Sprintf("candidate %d: name and resume_text are required", i))
			return
		}
	}

	// Set context timeout
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	report, err := h.orch.Run(ctx, &req)
	if err != nil {
		log.Printf("evaluate error: %v", err)
		writeError(w, http.StatusInternalServerError, "evaluation failed: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, report)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
