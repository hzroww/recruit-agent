package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"muilAgent/internal/agent"
	"muilAgent/internal/llm"
	"muilAgent/internal/orchestrator"
)

func TestEvaluate_MissingJobDescription(t *testing.T) {
	orch := orchestrator.New(
		agent.NewResumeAgent(llm.NewMockClient([]string{})),
		agent.NewInterviewAgent(llm.NewMockClient([]string{})),
		agent.NewTechReviewAgent(llm.NewMockClient([]string{})),
		agent.NewDecisionAgent(llm.NewMockClient([]string{})),
	)

	router := NewRouter(orch)

	body := bytes.NewReader([]byte(
		`{"job":{"title":"","type":"tech","description":""},"candidates":[{"name":"test","resume_text":"test"}]}`,
	))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/evaluate", body)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

func TestEvaluate_NoCandidates(t *testing.T) {
	orch := orchestrator.New(
		agent.NewResumeAgent(llm.NewMockClient([]string{})),
		agent.NewInterviewAgent(llm.NewMockClient([]string{})),
		agent.NewTechReviewAgent(llm.NewMockClient([]string{})),
		agent.NewDecisionAgent(llm.NewMockClient([]string{})),
	)

	router := NewRouter(orch)

	body := bytes.NewReader([]byte(
		`{"job":{"title":"test","type":"tech","description":"desc"},"candidates":[]}`,
	))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/evaluate", body)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

func TestHealthCheck(t *testing.T) {
	router := NewRouter(nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}
