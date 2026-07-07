package api

import (
	"encoding/json"
	"net/http"
	"strings"

	backendmodel "muilAgent/backend/internal/model"
)

// CreateJob 处理 POST /api/v1/jobs
func (h *Handler) CreateJob(w http.ResponseWriter, r *http.Request) {
	var req backendmodel.CreateJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)

	if req.Title == "" || req.Description == "" {
		writeError(w, http.StatusBadRequest, "title and description are required")
		return
	}
	if req.Type != "tech" && req.Type != "non-tech" {
		writeError(w, http.StatusBadRequest, "type must be 'tech' or 'non-tech'")
		return
	}

	job := backendmodel.JobModel{
		UserID:           getUserID(r),
		Title:            req.Title,
		Type:             req.Type,
		Description:      req.Description,
		Requirements:     req.Requirements,
		Responsibilities: req.Responsibilities,
	}
	if result := h.db.Create(&job); result.Error != nil {
		writeError(w, http.StatusInternalServerError, "failed to create job")
		return
	}

	// 异步分析 JD，生成评分维度
	analyzeJD(h.db, h.jdAgent, job.ID)

	writeJSON(w, http.StatusCreated, job)
}

// ListJobs 处理 GET /api/v1/jobs
func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	userID := getUserID(r)
	var jobs []backendmodel.JobModel
	if result := h.db.Where("user_id = ?", userID).Order("created_at ASC").Find(&jobs); result.Error != nil {
		writeError(w, http.StatusInternalServerError, "failed to list jobs")
		return
	}

	// 计算每个岗位的候选人数量
	for i := range jobs {
		var count int64
		if result := h.db.Model(&backendmodel.CandidateModel{}).Where("job_id = ?", jobs[i].ID).Count(&count); result.Error != nil {
			writeError(w, http.StatusInternalServerError, "failed to list jobs")
			return
		}
		jobs[i].CandidateCount = int(count)
	}

	writeJSON(w, http.StatusOK, jobs)
}

// GetJob 处理 GET /api/v1/jobs/{jobID}
func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	userID := getUserID(r)

	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	var count int64
	if result := h.db.Model(&backendmodel.CandidateModel{}).Where("job_id = ?", job.ID).Count(&count); result.Error != nil {
		writeError(w, http.StatusInternalServerError, "failed to get job candidates")
		return
	}
	job.CandidateCount = int(count)

	writeJSON(w, http.StatusOK, job)
}
