package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

// ResumeAgent 解析评估候选人简历
type ResumeAgent struct {
	client llm.LLMClient
}

// NewResumeAgent 创建 Resume Agent 实例
func NewResumeAgent(client llm.LLMClient) *ResumeAgent {
	return &ResumeAgent{client: client}
}

// Name 返回 Agent 名称
func (a *ResumeAgent) Name() string { return "ResumeAgent" }

// Evaluate 评估候选人简历，返回结构化的 ResumeResult
func (a *ResumeAgent) Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error) {
	// 输入校验
	if strings.TrimSpace(input.ResumeText) == "" {
		return nil, fmt.Errorf("resume text is empty")
	}

	// 加载 system prompt
	systemPrompt, err := llm.LoadPrompt("resume_system.txt")
	if err != nil {
		return nil, fmt.Errorf("load prompt: %w", err)
	}

	// 构建 user message
	userMsg := fmt.Sprintf("岗位描述：\n%s", input.JobDescription)
	if len(input.Dimensions) > 0 {
		dimJSON, _ := json.MarshalIndent(input.Dimensions, "", "  ")
		userMsg += fmt.Sprintf("\n\n评分维度：\n%s", string(dimJSON))
	}
	userMsg += fmt.Sprintf("\n\n候选人简历：\n%s", input.ResumeText)

	// 调用 LLM
	resp, err := a.client.Chat(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userMsg},
	})
	if err != nil {
		return nil, fmt.Errorf("llm call: %w", err)
	}

	// 解析返回
	var result model.ResumeResult
	if err := json.Unmarshal([]byte(extractJSON(resp)), &result); err != nil {
		return nil, fmt.Errorf("parse response: %w\nraw response: %s", err, resp)
	}

	// 代码计算加权分，避免 LLM 直接给总分导致的不可控偏差
	if len(input.Dimensions) > 0 {
		result.MatchScore = computeWeightedScore(result.DimensionScores, input.Dimensions)
	}

	return &AgentOutput{
		AgentName: a.Name(),
		Resume:    &result,
	}, nil
}

// computeWeightedScore 按维度权重（自动归一化）计算加权总分
func computeWeightedScore(scores []model.DimensionScore, dimensions []model.ScoringDimension) float64 {
	weightMap := make(map[string]float64)
	totalWeight := 0.0
	for _, d := range dimensions {
		totalWeight += d.Weight
	}
	if totalWeight == 0 {
		return 0
	}
	for _, d := range dimensions {
		weightMap[d.ID] = d.Weight / totalWeight
	}
	var total float64
	for _, s := range scores {
		if w, ok := weightMap[s.ID]; ok {
			total += float64(s.Score) * w
		}
	}
	return math.Round(total*10) / 10
}

// extractJSON 从 LLM 返回中提取 JSON（处理可能包裹在 ``` 中的情况）
func extractJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```json") {
		raw = strings.TrimPrefix(raw, "```json")
	} else if strings.HasPrefix(raw, "```") {
		raw = strings.TrimPrefix(raw, "```")
	}
	if strings.HasSuffix(raw, "```") {
		raw = strings.TrimSuffix(raw, "```")
	}
	raw = strings.TrimSpace(raw)

	// 只提取第一个 { 到最后一个 } 之间的内容，去掉 LLM 可能在末尾附加的分号、文字等
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start != -1 && end != -1 && end > start {
		raw = raw[start : end+1]
	}
	return raw
}
