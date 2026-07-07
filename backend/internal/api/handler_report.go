package api

import (
	"encoding/json"
	"net/http"
	"sort"

	backendmodel "muilAgent/backend/internal/model"
	agentmodel "muilAgent/internal/model"
)

// GetReport 处理 GET /api/v1/jobs/{jobID}/report
//
// Decision Agent 运行前（decision_pending = true）：按加权 overall_score 临时排序。
// Decision Agent 运行后（decision_pending = false）：按 Decision Agent 给出的 rank 排序。
func (h *Handler) GetReport(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	userID := getUserID(r)

	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	var candidates []backendmodel.CandidateModel
	h.db.Where("job_id = ? AND status = ?", job.ID, "completed").Find(&candidates)

	decisionPending := true
	for _, c := range candidates {
		if c.Decision == nil {
			continue
		}
		var dr agentmodel.DecisionResult
		if json.Unmarshal(c.Decision, &dr) == nil && dr.FinalTier != "" {
			decisionPending = false
		}
	}

	rankings := make([]agentmodel.Ranking, 0, len(candidates))
	for _, c := range candidates {
		var assessment agentmodel.CandidateAssessment
		if err := json.Unmarshal(c.Assessment, &assessment); err != nil {
			continue
		}

		var dr *agentmodel.DecisionResult
		if c.Decision != nil {
			var d agentmodel.DecisionResult
			if err := json.Unmarshal(c.Decision, &d); err == nil && d.FinalTier != "" {
				dr = &d
			}
		}

		score := 0
		tier := "pending"
		rationale := ""
		rank := 0

		if dr != nil {
			score = dr.OverallScore
			tier = dr.FinalTier
			rationale = dr.Rationale
			rank = dr.Rank
		} else if c.OverallScore != nil {
			score = *c.OverallScore
		}

		techDepth := ""
		if assessment.TechReview != nil {
			techDepth = assessment.TechReview.DepthRating
		}

		strengths := safeSlice(assessment.Resume, func(res *agentmodel.ResumeResult) []string { return res.Highlights })
		risks := safeSlice(assessment.Resume, func(res *agentmodel.ResumeResult) []string { return res.Concerns })
		focus := safeSlice(assessment.Interview, func(iv *agentmodel.InterviewResult) []string { return iv.ScoreDimensions })

		var dimensionScores []agentmodel.DimensionScore
		resumeMatch := float64(score)
		if assessment.Resume != nil {
			dimensionScores = assessment.Resume.DimensionScores
			resumeMatch = assessment.Resume.MatchScore
		}
		if dimensionScores == nil {
			dimensionScores = []agentmodel.DimensionScore{}
		}

		var questions []agentmodel.Question
		if assessment.Interview != nil {
			questions = append(questions, assessment.Interview.TechQuestions...)
			questions = append(questions, assessment.Interview.BehaviorQuestions...)
		}
		if questions == nil {
			questions = []agentmodel.Question{}
		}

		rankings = append(rankings, agentmodel.Ranking{
			Rank: rank,
			Name: c.Name,
			Scores: agentmodel.ScoreBreakdown{
				ResumeMatch:     resumeMatch,
				DimensionScores: dimensionScores,
				TechDepth:       techDepth,
				Overall:         score,
			},
			Tier:            tier,
			Rationale:       rationale,
			Strengths:       strengths,
			Risks:           risks,
			InterviewFocus:  focus,
			CustomQuestions: questions,
		})
	}

	// 排序：已决策按 rank 升序，未决策按加权分降序
	if !decisionPending {
		sort.Slice(rankings, func(i, j int) bool {
			return rankings[i].Rank < rankings[j].Rank
		})
	} else {
		sort.Slice(rankings, func(i, j int) bool {
			return rankings[i].Scores.Overall > rankings[j].Scores.Overall
		})
		for i := range rankings {
			rankings[i].Rank = i + 1
		}
	}

	// 收集梯队（仅在决策完成后展示）
	firstTier, secondTier, thirdTier := []string{}, []string{}, []string{}
	summary := ""
	if !decisionPending {
		for _, rk := range rankings {
			switch rk.Tier {
			case "first":
				firstTier = append(firstTier, rk.Name)
			case "second":
				secondTier = append(secondTier, rk.Name)
			default:
				thirdTier = append(thirdTier, rk.Name)
			}
		}
		summary = "建议优先面试第一梯队候选人"
		if len(firstTier) > 0 {
			names := ""
			for i, n := range firstTier {
				if i > 0 {
					names += "、"
				}
				names += n
			}
			summary += "：" + names
		}
	}

	report := agentmodel.Report{
		JobTitle:        job.Title,
		JobType:         agentmodel.JobType(job.Type),
		DecisionPending: decisionPending,
		Rankings:        rankings,
		Recommendation: agentmodel.Recommendation{
			FirstTier:  firstTier,
			SecondTier: secondTier,
			ThirdTier:  thirdTier,
			Summary:    summary,
		},
	}

	writeJSON(w, http.StatusOK, report)
}

// safeSlice 从可能为 nil 的指针中安全提取字符串切片，避免返回 null JSON 数组
func safeSlice[T any](ptr *T, getter func(*T) []string) []string {
	if ptr == nil {
		return []string{}
	}
	s := getter(ptr)
	if s == nil {
		return []string{}
	}
	return s
}
