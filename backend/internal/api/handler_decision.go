package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	backendmodel "muilAgent/backend/internal/model"
	agentmodel "muilAgent/internal/model"
)

// Decide 处理 POST /api/v1/jobs/{jobID}/decide
// 综合所有已完成候选人的评估数据，调用 Decision Agent 生成最终排名和梯队，
// 并将决策结果回写到每个候选人的 tier / decision 字段。
func (h *Handler) Decide(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	userID := getUserID(r)

	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	if !job.ScoringReady {
		writeError(w, http.StatusBadRequest, "job analysis not complete")
		return
	}

	var candidates []backendmodel.CandidateModel
	h.db.Where("job_id = ? AND status = ?", job.ID, "completed").Find(&candidates)
	if len(candidates) == 0 {
		writeError(w, http.StatusBadRequest, "no completed candidates to decide")
		return
	}

	// 构建 Assessment 列表
	assessments := make([]*agentmodel.CandidateAssessment, 0, len(candidates))
	for _, c := range candidates {
		var a agentmodel.CandidateAssessment
		if err := json.Unmarshal(c.Assessment, &a); err != nil {
			continue
		}
		a.CandidateName = c.Name
		assessments = append(assessments, &a)
	}

	agentJob := &agentmodel.Job{
		Title:       job.Title,
		Type:        agentmodel.JobType(job.Type),
		Description: job.Description,
	}
	if job.Requirements != "" {
		agentJob.Description += "\n\nRequirements:\n" + job.Requirements
	}
	if job.Responsibilities != "" {
		agentJob.Description += "\n\nResponsibilities:\n" + job.Responsibilities
	}

	// 附加评分维度信息
	if job.ScoringConfig != nil {
		var config agentmodel.JobScoringConfig
		if err := json.Unmarshal(job.ScoringConfig, &config); err == nil {
			agentJob.Description += "\n评分维度："
			dimJSON, _ := json.Marshal(config.Dimensions)
			agentJob.Description += string(dimJSON)
		}
	}

	// 用独立的 background context，避免前端 HTTP 超时取消 LLM 调用
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	report, err := h.orch.MakeDecision(ctx, agentJob, assessments)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "decision failed, please retry")
		return
	}

	// 回写每个候选人的 decision 和 tier
	for _, ranking := range report.Rankings {
		for _, c := range candidates {
			if c.Name != ranking.Name {
				continue
			}
			decisionResult := agentmodel.DecisionResult{
				Rank:         ranking.Rank,
				FinalTier:    ranking.Tier,
				Rationale:    ranking.Rationale,
				OverallScore: ranking.Scores.Overall,
				DecidedAt:    time.Now().UTC().Format(time.RFC3339),
			}
			decisionJSON, _ := json.Marshal(decisionResult)

			updates := map[string]interface{}{
				"tier":          ranking.Tier,
				"overall_score": ranking.Scores.Overall,
				"decision":      decisionJSON,
			}
			h.db.Model(&c).Updates(updates)

			// 同时更新 assessment 中的 decision 节点
			var a agentmodel.CandidateAssessment
			if err := json.Unmarshal(c.Assessment, &a); err == nil {
				a.Decision = &decisionResult
				updatedAssessment, _ := json.Marshal(a)
				h.db.Model(&c).Update("assessment", updatedAssessment)
			}
			break
		}
	}

	writeJSON(w, http.StatusOK, report)
}
