package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"

	agentmodel "muilAgent/internal/model"
	"muilAgent/internal/orchestrator"
	backendmodel "muilAgent/backend/internal/model"
)

// evaluateAsync 在后台 goroutine 中评估单个候选人。
// 评估完成后将结果写入 candidates 表。
func evaluateAsync(db *gorm.DB, orch *orchestrator.Orchestrator, candidateID uint) {
	go func() {
		var candidate backendmodel.CandidateModel
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[evaluator] panic recovering candidate %d: %v", candidateID, r)
				db.Model(&candidate).Updates(map[string]interface{}{
					"status":        "failed",
					"error_message": fmt.Sprintf("panic: %v", r),
				})
			}
		}()
		// 短暂延迟确保 HTTP 响应已返回
		time.Sleep(100 * time.Millisecond)

		// 加载候选人
		if err := db.First(&candidate, candidateID).Error; err != nil {
			log.Printf("[evaluator] candidate %d not found: %v", candidateID, err)
			return
		}

		// 加载岗位
		var job backendmodel.JobModel
		if err := db.First(&job, candidate.JobID).Error; err != nil {
			log.Printf("[evaluator] job %d not found: %v", candidate.JobID, err)
			return
		}

		// 更新状态为 analyzing
		if err := db.Model(&candidate).Update("status", "analyzing").Error; err != nil {
			log.Printf("[evaluator] update status to analyzing failed: %v", err)
			return
		}

		// 构造 Agent 管道输入
		desc := job.Description
		if job.Requirements != "" {
			desc += "\n\nRequirements:\n" + job.Requirements
		}
		if job.Responsibilities != "" {
			desc += "\n\nResponsibilities:\n" + job.Responsibilities
		}
		agentJob := &agentmodel.Job{
			Title:       job.Title,
			Type:        agentmodel.JobType(job.Type),
			Description: desc,
		}
		agentCandidate := &agentmodel.Candidate{
			Name:           candidate.Name,
			ResumeText:     candidate.ResumeText,
			PortfolioTexts: []string{}, // V1 无作品集
		}

		// 调用 Agent
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		assessment := orch.EvaluateSingle(ctx, agentJob, agentCandidate)

		// 序列化评估结果
		assessmentJSON, err := json.Marshal(assessment)
		if err != nil {
			log.Printf("[evaluator] marshal assessment: %v", err)
			db.Model(&candidate).Updates(map[string]interface{}{
				"status":        "failed",
				"error_message": "failed to serialize assessment",
			})
			return
		}

		// 计算分数和梯队
		overallScore := 0
		tier := "third"
		if assessment.Resume != nil {
			overallScore = assessment.Resume.MatchScore
			if overallScore >= 80 {
				tier = "first"
			} else if overallScore >= 60 {
				tier = "second"
			}
		}

		// 写入结果
		if len(assessment.Errors) > 0 {
			errMsg := ""
			for _, e := range assessment.Errors {
				errMsg += e + "; "
			}
			db.Model(&candidate).Updates(map[string]interface{}{
				"status":        "failed",
				"error_message": errMsg,
			})
			return
		}

		db.Model(&candidate).Updates(map[string]interface{}{
			"status":        "completed",
			"overall_score": overallScore,
			"tier":          tier,
			"assessment":    assessmentJSON,
		})
		log.Printf("[evaluator] candidate %d (%s) evaluation completed, score=%d, tier=%s",
			candidateID, candidate.Name, overallScore, tier)
	}()
}
