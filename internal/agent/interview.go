package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

// InterviewAgent 基于结构化简历生成面试问题和评分维度
type InterviewAgent struct {
	client llm.LLMClient
}

// NewInterviewAgent 创建 Interview Agent 实例
func NewInterviewAgent(client llm.LLMClient) *InterviewAgent {
	return &InterviewAgent{client: client}
}

// Name 返回 Agent 名称
func (a *InterviewAgent) Name() string { return "InterviewAgent" }

// Evaluate 根据岗位描述和结构化简历生成面试问题
func (a *InterviewAgent) Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error) {
	if input.StructuredResume == nil {
		return nil, fmt.Errorf("structured resume is required")
	}

	systemPrompt, err := llm.LoadPrompt("interview_system.txt")
	if err != nil {
		return nil, fmt.Errorf("load prompt: %w", err)
	}

	// 将结构化简历序列化后传给 LLM
	resumeJSON, err := json.MarshalIndent(input.StructuredResume, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal resume: %w", err)
	}

	userMsg := fmt.Sprintf("岗位描述：\n%s\n\n候选人结构化简历分析：\n%s",
		input.JobDescription, string(resumeJSON))

	resp, err := a.client.Chat(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userMsg},
	})
	if err != nil {
		return nil, fmt.Errorf("llm call: %w", err)
	}

	var result model.InterviewResult
	if err := json.Unmarshal([]byte(extractJSON(resp)), &result); err != nil {
		return nil, fmt.Errorf("parse response: %w\nraw: %s", err, resp)
	}

	return &AgentOutput{
		AgentName: a.Name(),
		Interview: &result,
	}, nil
}
