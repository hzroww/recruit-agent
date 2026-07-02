package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

// TechReviewAgent 评估候选人的代码/项目技术质量，交叉验证简历声称的能力
type TechReviewAgent struct {
	client llm.LLMClient
}

// NewTechReviewAgent 创建 Tech Review Agent 实例
func NewTechReviewAgent(client llm.LLMClient) *TechReviewAgent {
	return &TechReviewAgent{client: client}
}

// Name 返回 Agent 名称
func (a *TechReviewAgent) Name() string { return "TechReviewAgent" }

// Evaluate 基于岗位描述、结构化简历和代码材料进行技术评审
func (a *TechReviewAgent) Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error) {
	// 无作品材料时，直接返回空评估（不是错误）
	if len(input.PortfolioTexts) == 0 || allEmpty(input.PortfolioTexts) {
		return &AgentOutput{
			AgentName: a.Name(),
			TechReview: &model.TechReviewResult{
				NoMaterial:  true,
				DepthRating: "无可评估材料",
			},
		}, nil
	}

	if input.StructuredResume == nil {
		return nil, fmt.Errorf("structured resume is required for tech review")
	}

	systemPrompt, err := llm.LoadPrompt("techreview_system.txt")
	if err != nil {
		return nil, fmt.Errorf("load prompt: %w", err)
	}

	resumeJSON, err := json.MarshalIndent(input.StructuredResume, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal resume: %w", err)
	}

	userMsg := fmt.Sprintf(
		"岗位描述：\n%s\n\n候选人简历分析：\n%s\n\n候选人提供的代码/项目材料：\n%s",
		input.JobDescription,
		string(resumeJSON),
		strings.Join(input.PortfolioTexts, "\n---\n"),
	)

	resp, err := a.client.Chat(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userMsg},
	})
	if err != nil {
		return nil, fmt.Errorf("llm call: %w", err)
	}

	var result model.TechReviewResult
	if err := json.Unmarshal([]byte(extractJSON(resp)), &result); err != nil {
		return nil, fmt.Errorf("parse response: %w\nraw: %s", err, resp)
	}

	return &AgentOutput{
		AgentName:  a.Name(),
		TechReview: &result,
	}, nil
}

// allEmpty 检查字符串切片中所有元素是否都是空白
func allEmpty(ss []string) bool {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return false
		}
	}
	return true
}
