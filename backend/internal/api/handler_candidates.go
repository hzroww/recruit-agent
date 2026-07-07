package api

import (
	"encoding/json"
	"net/http"
	"strings"

	backendmodel "muilAgent/backend/internal/model"
)

// CreateCandidate 处理 POST /api/v1/jobs/{jobID}/candidates
func (h *Handler) CreateCandidate(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	userID := getUserID(r)

	// 验证岗位存在且属于当前用户
	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	// 检查 JD 分析是否完成
	if !job.ScoringReady {
		writeError(w, http.StatusConflict, "job analysis not ready, please wait")
		return
	}

	var req backendmodel.CreateCandidateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	req.ResumeText = strings.TrimSpace(req.ResumeText)

	if req.ResumeText == "" {
		writeError(w, http.StatusBadRequest, "resume_text is required")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	candidate := backendmodel.CandidateModel{
		JobID:      job.ID,
		Name:       name,
		ResumeText: req.ResumeText,
		FileName:   name + ".txt",
		Status:     "pending",
	}
	if result := h.db.Create(&candidate); result.Error != nil {
		writeError(w, http.StatusInternalServerError, "failed to create candidate")
		return
	}

	// 异步启动评估
	evaluateAsync(h.db, h.orch, candidate.ID)

	writeJSON(w, http.StatusCreated, candidate)
}

// ListCandidates 处理 GET /api/v1/jobs/{jobID}/candidates
func (h *Handler) ListCandidates(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	userID := getUserID(r)

	// 验证岗位存在且属于当前用户
	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	var candidates []backendmodel.CandidateModel
	if result := h.db.Where("job_id = ?", job.ID).Order("created_at ASC").Find(&candidates); result.Error != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch candidates")
		return
	}

	// 确保空数组返回 [] 而非 null
	if candidates == nil {
		candidates = []backendmodel.CandidateModel{}
	}

	writeJSON(w, http.StatusOK, candidates)
}

// GetCandidate 处理 GET /api/v1/jobs/{jobID}/candidates/{candidateID}
func (h *Handler) GetCandidate(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	candidateID := r.PathValue("candidateID")
	userID := getUserID(r)

	// 验证岗位存在且属于当前用户
	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	var candidate backendmodel.CandidateModel
	if result := h.db.Where("id = ? AND job_id = ?", candidateID, job.ID).First(&candidate); result.Error != nil {
		writeError(w, http.StatusNotFound, "candidate not found")
		return
	}

	writeJSON(w, http.StatusOK, candidate)
}

// DeleteCandidate 处理 DELETE /api/v1/jobs/{jobID}/candidates/{candidateID}
func (h *Handler) DeleteCandidate(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	candidateID := r.PathValue("candidateID")
	userID := getUserID(r)

	// 验证岗位存在且属于当前用户
	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	// 查找候选人
	var candidate backendmodel.CandidateModel
	if result := h.db.Where("id = ? AND job_id = ?", candidateID, job.ID).First(&candidate); result.Error != nil {
		writeError(w, http.StatusNotFound, "candidate not found")
		return
	}

	if result := h.db.Delete(&candidate); result.Error != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete candidate")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "deleted"})
}
