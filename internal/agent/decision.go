package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

// DecisionAgent 综合所有评估结果，做出最终招聘决策
type DecisionAgent struct {
	client llm.LLMClient
}

// NewDecisionAgent 创建 Decision Agent 实例
func NewDecisionAgent(client llm.LLMClient) *DecisionAgent {
	return &DecisionAgent{client: client}
}

// Name 返回 Agent 名称
func (a *DecisionAgent) Name() string { return "DecisionAgent" }

// Evaluate 综合所有候选人的评估结果，生成排名和推荐报告
func (a *DecisionAgent) Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error) {
	// 加载 system prompt
	systemPrompt, err := llm.LoadPrompt("decision_system.txt")
	if err != nil {
		return nil, fmt.Errorf("load prompt: %w", err)
	}

	// input.ResumeText 在这里复用为所有评估结果的 JSON
	userMsg := fmt.Sprintf("岗位描述：\n%s\n\n所有候选人的评估结果：\n%s",
		input.JobDescription, input.ResumeText)

	// 调用 LLM
	resp, err := a.client.Chat(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userMsg},
	})
	if err != nil {
		return nil, fmt.Errorf("llm call: %w", err)
	}

	// 解析返回的 Report
	var report model.Report
	report.JobTitle = input.JobDescription[:min(50, len(input.JobDescription))]
	if err := json.Unmarshal([]byte(extractJSON(resp)), &report); err != nil {
		return nil, fmt.Errorf("parse response: %w\nraw: %s", err, resp)
	}

	return &AgentOutput{
		AgentName: a.Name(),
		Report:    &report,
	}, nil
}
