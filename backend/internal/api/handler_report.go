package api

import (
	"encoding/json"
	"net/http"
	"sort"

	agentmodel "muilAgent/internal/model"
	backendmodel "muilAgent/backend/internal/model"
)

// GetReport 处理 GET /api/v1/jobs/{jobID}/report
func (h *Handler) GetReport(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	userID := getUserID(r)

	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	var candidates []backendmodel.CandidateModel
	if result := h.db.Where("job_id = ? AND status = ?", job.ID, "completed").Find(&candidates); result.Error != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch candidates")
		return
	}

	// 组装排名
	rankings := make([]agentmodel.Ranking, 0, len(candidates))
	for _, c := range candidates {
		var assessment agentmodel.CandidateAssessment
		if err := json.Unmarshal(c.Assessment, &assessment); err != nil {
			continue
		}

		score := 0
		tier := "third"
		if c.OverallScore != nil {
			score = *c.OverallScore
		}
		if c.Tier != "" {
			tier = c.Tier
		}

		techDepth := ""
		if assessment.TechReview != nil {
			techDepth = assessment.TechReview.DepthRating
		}

		strengths := []string{}
		risks := []string{}
		if assessment.Resume != nil {
			strengths = assessment.Resume.Highlights
			risks = assessment.Resume.Concerns
		}
		if strengths == nil {
			strengths = []string{}
		}
		if risks == nil {
			risks = []string{}
		}

		questions := []agentmodel.Question{}
		if assessment.Interview != nil {
			questions = append(questions, assessment.Interview.TechQuestions...)
			questions = append(questions, assessment.Interview.BehaviorQuestions...)
		}
		if questions == nil {
			questions = []agentmodel.Question{}
		}

		focus := []string{}
		if assessment.Interview != nil {
			focus = assessment.Interview.ScoreDimensions
		}
		if focus == nil {
			focus = []string{}
		}

		rankings = append(rankings, agentmodel.Ranking{
			Name: c.Name,
			Scores: agentmodel.ScoreBreakdown{
				ResumeMatch: score,
				TechDepth:   techDepth,
				Overall:     score,
			},
			Tier:           tier,
			Strengths:      strengths,
			Risks:          risks,
			InterviewFocus: focus,
			CustomQuestions: questions,
		})
	}

	// 按分数降序排序
	sort.Slice(rankings, func(i, j int) bool {
		return rankings[i].Scores.Overall > rankings[j].Scores.Overall
	})

	// 设置排名和分梯队
	firstTier := []string{}
	secondTier := []string{}
	thirdTier := []string{}
	for i := range rankings {
		rankings[i].Rank = i + 1
		switch rankings[i].Tier {
		case "first":
			firstTier = append(firstTier, rankings[i].Name)
		case "second":
			secondTier = append(secondTier, rankings[i].Name)
		default:
			thirdTier = append(thirdTier, rankings[i].Name)
		}
	}

	summary := "暂无候选人，请先上传简历"
	if len(rankings) > 0 {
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
		JobTitle: job.Title,
		JobType:  agentmodel.JobType(job.Type),
		Rankings: rankings,
		Recommendation: agentmodel.Recommendation{
			FirstTier:  firstTier,
			SecondTier: secondTier,
			ThirdTier:  thirdTier,
			Summary:    summary,
		},
	}

	writeJSON(w, http.StatusOK, report)
}
