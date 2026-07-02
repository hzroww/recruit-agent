package agent

import (
	"context"
	"testing"

	"muilAgent/internal/llm"
)

func TestDecisionAgent_Success(t *testing.T) {
	mockResp := `{
		"rankings": [
			{
				"rank": 1,
				"name": "张三",
				"scores": {"resume_match": 85, "tech_depth": "深度", "overall": 88},
				"tier": "first",
				"strengths": ["5年Go经验"],
				"risks": ["经历空白期"],
				"interview_focus": ["系统设计能力"],
				"custom_questions": [
					{"category": "系统设计", "question": "如何处理缓存击穿？"}
				]
			}
		],
		"recommendation": {
			"first_tier": ["张三"],
			"second_tier": [],
			"third_tier": [],
			"summary": "建议优先面试张三"
		}
	}`

	mock := llm.NewMockClient([]string{mockResp})
	agent := NewDecisionAgent(mock)

	input := &AgentInput{
		JobDescription: "后端开发工程师",
		ResumeText:     `[{"candidate_name":"张三","resume":{"skills":["Go"]}}]`,
	}

	output, err := agent.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.Report == nil {
		t.Fatal("expected report, got nil")
	}
	if len(output.Report.Rankings) != 1 {
		t.Errorf("expected 1 ranking, got %d", len(output.Report.Rankings))
	}
	if output.Report.Rankings[0].Tier != "first" {
		t.Errorf("expected tier 'first', got '%s'", output.Report.Rankings[0].Tier)
	}
}

func TestDecisionAgent_InvalidJSON(t *testing.T) {
	mock := llm.NewMockClient([]string{"not valid json"})
	agent := NewDecisionAgent(mock)

	input := &AgentInput{
		JobDescription: "后端开发工程师",
		ResumeText:     `[{}]`,
	}

	_, err := agent.Evaluate(context.Background(), input)
	if err == nil {
		t.Fatal("expected error for invalid JSON response, got nil")
	}
}

func TestDecisionAgent_EmptyResumeText(t *testing.T) {
	mockResp := `{
		"rankings": [],
		"recommendation": {
			"first_tier": [],
			"second_tier": [],
			"third_tier": [],
			"summary": "无候选人可评估"
		}
	}`

	mock := llm.NewMockClient([]string{mockResp})
	agent := NewDecisionAgent(mock)

	input := &AgentInput{
		JobDescription: "后端开发工程师",
		ResumeText:     "",
	}

	output, err := agent.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.Report == nil {
		t.Fatal("expected report, got nil")
	}
	if len(output.Report.Rankings) != 0 {
		t.Errorf("expected 0 rankings, got %d", len(output.Report.Rankings))
	}
}
