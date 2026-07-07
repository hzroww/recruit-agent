package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

// JDAnalysisAgent 分析岗位描述，生成评分维度和权重配置
type JDAnalysisAgent struct {
	client llm.LLMClient
}

// NewJDAnalysisAgent 创建 JD Analysis Agent 实例
func NewJDAnalysisAgent(client llm.LLMClient) *JDAnalysisAgent {
	return &JDAnalysisAgent{client: client}
}

// Name 返回 Agent 名称
func (a *JDAnalysisAgent) Name() string { return "JDAnalysisAgent" }

// Analyze 分析岗位描述，返回评分维度配置
func (a *JDAnalysisAgent) Analyze(ctx context.Context, jobDesc string) (*model.JobScoringConfig, error) {
	if strings.TrimSpace(jobDesc) == "" {
		return nil, fmt.Errorf("job description is empty")
	}
	systemPrompt, err := llm.LoadPrompt("jd_analysis_system.txt")
	if err != nil {
		return nil, fmt.Errorf("load prompt: %w", err)
	}
	resp, err := a.client.Chat(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: jobDesc},
	})
	if err != nil {
		return nil, fmt.Errorf("llm call: %w", err)
	}
	var config model.JobScoringConfig
	if err := json.Unmarshal([]byte(extractJSON(resp)), &config); err != nil {
		return nil, fmt.Errorf("parse response: %w\nraw: %s", err, resp)
	}
	if len(config.Dimensions) == 0 {
		return nil, fmt.Errorf("no dimensions returned")
	}
	config.AnalyzedAt = time.Now().UTC().Format(time.RFC3339)
	return &config, nil
}
