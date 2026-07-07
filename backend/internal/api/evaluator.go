package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"

	"muilAgent/internal/agent"
	agentmodel "muilAgent/internal/model"
	"muilAgent/internal/orchestrator"
	backendmodel "muilAgent/backend/internal/model"
)

// analyzeJD 在后台 goroutine 中分析岗位描述，生成评分维度配置。
// 分析完成后将结果写入 jobs 表，并将 scoring_ready 置为 true。
func analyzeJD(db *gorm.DB, jdAgent *agent.JDAnalysisAgent, jobID uint) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[jd-analysis] panic job %d: %v", jobID, r)
			}
		}()
		// 短暂延迟确保 HTTP 响应已返回
		time.Sleep(100 * time.Millisecond)

		var job backendmodel.JobModel
		if err := db.First(&job, jobID).Error; err != nil {
			log.Printf("[jd-analysis] job %d not found: %v", jobID, err)
			return
		}

		desc := fmt.Sprintf("岗位名称：%s\n岗位类型：%s\n岗位描述：\n%s",
			job.Title, job.Type, job.Description)
		if job.Requirements != "" {
			desc += "\n\n岗位要求：\n" + job.Requirements
		}
		if job.Responsibilities != "" {
			desc += "\n\n岗位职责：\n" + job.Responsibilities
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		config, err := jdAgent.Analyze(ctx, desc)
		if err != nil {
			log.Printf("[jd-analysis] job %d analysis failed: %v", jobID, err)
			return
		}

		configJSON, _ := json.Marshal(config)
		db.Model(&job).Updates(map[string]interface{}{
			"scoring_config": configJSON,
			"scoring_ready":  true,
		})
		log.Printf("[jd-analysis] job %d completed, %d dimensions", jobID, len(config.Dimensions))
	}()
}

// evaluateAsync 在后台 goroutine 中评估单个候选人。
// 评估完成后将结果写入 candidates 表。tier 由 Decision Agent 决策时写入，此处不设定。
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

		// 解析岗位的评分维度配置
		var dimensions []agentmodel.ScoringDimension
		if job.ScoringConfig != nil {
			var config agentmodel.JobScoringConfig
			if err := json.Unmarshal(job.ScoringConfig, &config); err == nil {
				dimensions = config.Dimensions
			}
		}

		// 调用 Agent
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		assessment := orch.EvaluateSingle(ctx, agentJob, agentCandidate, dimensions)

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

		overallScore := 0
		if assessment.Resume != nil {
			overallScore = int(assessment.Resume.MatchScore)
		}
		// tier 不在此处设定，由 Decision Agent 决策后写入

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
			"assessment":    assessmentJSON,
		})
		log.Printf("[evaluator] candidate %d (%s) completed, score=%d", candidateID, candidate.Name, overallScore)
	}()
}
