package agent

import (
	"context"
	"testing"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

func TestInterviewAgent_Success(t *testing.T) {
	mockResp := `{
		"tech_questions": [
			{"category": "系统设计", "question": "如何处理高并发场景？"}
		],
		"behavior_questions": [
			{"category": "团队协作", "question": "描述一次你解决团队冲突的经历"}
		],
		"score_dimensions": ["技术深度", "沟通能力", "架构能力"]
	}`

	mock := llm.NewMockClient([]string{mockResp})
	agent := NewInterviewAgent(mock)

	input := &AgentInput{
		JobDescription: "负责核心API设计与实现",
		StructuredResume: &model.ResumeResult{
			Skills:     []string{"Go", "Redis"},
			MatchScore: 85,
			Concerns:   []string{"经历空白期"},
		},
	}

	output, err := agent.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.Interview == nil {
		t.Fatal("expected interview result, got nil")
	}
	if len(output.Interview.TechQuestions) != 1 {
		t.Errorf("expected 1 tech question, got %d", len(output.Interview.TechQuestions))
	}
	if len(output.Interview.BehaviorQuestions) != 1 {
		t.Errorf("expected 1 behavior question, got %d", len(output.Interview.BehaviorQuestions))
	}
}

func TestInterviewAgent_MissingResume(t *testing.T) {
	agent := NewInterviewAgent(llm.NewMockClient([]string{}))
	input := &AgentInput{JobDescription: "test"}

	_, err := agent.Evaluate(context.Background(), input)
	if err == nil {
		t.Fatal("expected error for missing structured resume, got nil")
	}
}
