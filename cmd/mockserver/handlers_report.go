package main

import (
	"fmt"
	"net/http"
	"sort"

	"muilAgent/internal/model"
)

// GetReport 处理 GET /api/v1/jobs/{jobID}/report。
//
// 汇总该岗位下全部候选人的假评估数据，按 overall_score 排序生成 Decision Agent
// 风格的报告结构（rankings + recommendation），与设计文档附录字段保持一致。
func (s *Server) GetReport(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	job, ok := s.store.GetJob(jobID)
	if !ok {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	candidates := s.store.ListCandidates(jobID)
	sorted := append([]*CandidateRecord(nil), candidates...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].OverallScore > sorted[j].OverallScore
	})

	rankings := make([]model.Ranking, 0, len(sorted))
	rec := model.Recommendation{}

	for i, c := range sorted {
		var techDepth string
		if c.Assessment.TechReview != nil {
			techDepth = c.Assessment.TechReview.DepthRating
		}

		var strengths, risks, interviewFocus []string
		var customQuestions []model.Question
		if c.Assessment.Resume != nil {
			strengths = c.Assessment.Resume.Highlights
			risks = c.Assessment.Resume.Concerns
		}
		if c.Assessment.Interview != nil {
			interviewFocus = c.Assessment.Interview.ScoreDimensions
			customQuestions = c.Assessment.Interview.TechQuestions
		}

		rankings = append(rankings, model.Ranking{
			Rank: i + 1,
			Name: c.Name,
			Scores: model.ScoreBreakdown{
				ResumeMatch: resumeMatchOf(c),
				TechDepth:   techDepth,
				Overall:     c.OverallScore,
			},
			Tier:            c.Tier,
			Strengths:       strengths,
			Risks:           risks,
			InterviewFocus:  interviewFocus,
			CustomQuestions: customQuestions,
		})

		switch c.Tier {
		case "first":
			rec.FirstTier = append(rec.FirstTier, c.Name)
		case "second":
			rec.SecondTier = append(rec.SecondTier, c.Name)
		default:
			rec.ThirdTier = append(rec.ThirdTier, c.Name)
		}
	}

	rec.Summary = summaryFor(len(sorted), rec)

	report := model.Report{
		JobTitle:       job.Title,
		JobType:        job.Type,
		Rankings:       rankings,
		Recommendation: rec,
	}
	writeJSON(w, http.StatusOK, report)
}

func resumeMatchOf(c *CandidateRecord) float64 {
	if c.Assessment.Resume != nil {
		return c.Assessment.Resume.MatchScore
	}
	return 0
}

func summaryFor(total int, rec model.Recommendation) string {
	if total == 0 {
		return "暂无候选人，请先上传简历"
	}
	if len(rec.FirstTier) > 0 {
		return fmt.Sprintf("建议优先面试第一梯队候选人：%v", rec.FirstTier)
	}
	return "暂无第一梯队候选人，建议从第二梯队中筛选面试对象"
}
