package agent

import (
	"context"
	"testing"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

func TestTechReviewAgent_Success(t *testing.T) {
	mockResp := `{
		"tech_stack_match": "技术栈高度匹配",
		"code_quality": "代码结构清晰，测试覆盖较好",
		"consistency_analysis": "简历声称的Go并发经验与代码中goroutine使用模式一致",
		"depth_rating": "深度",
		"no_material": false
	}`

	mock := llm.NewMockClient([]string{mockResp})
	agent := NewTechReviewAgent(mock)

	input := &AgentInput{
		JobDescription: "负责核心API设计与实现",
		StructuredResume: &model.ResumeResult{
			Skills: []string{"Go", "Docker"},
		},
		PortfolioTexts: []string{"func main() { ... }"},
	}

	output, err := agent.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.TechReview == nil {
		t.Fatal("expected tech review result, got nil")
	}
	if output.TechReview.NoMaterial {
		t.Error("expected material to be present")
	}
	if output.TechReview.DepthRating != "深度" {
		t.Errorf("expected depth_rating '深度', got '%s'", output.TechReview.DepthRating)
	}
}

func TestTechReviewAgent_NoMaterial(t *testing.T) {
	agent := NewTechReviewAgent(llm.NewMockClient([]string{}))

	input := &AgentInput{
		JobDescription:   "test",
		StructuredResume: &model.ResumeResult{Skills: []string{"Go"}},
		PortfolioTexts:   []string{}, // 空的
	}

	output, err := agent.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.TechReview == nil {
		t.Fatal("expected tech review result, got nil")
	}
	if !output.TechReview.NoMaterial {
		t.Error("expected NoMaterial to be true for empty portfolio")
	}
}

func TestTechReviewAgent_AllWhitespace(t *testing.T) {
	agent := NewTechReviewAgent(llm.NewMockClient([]string{}))

	input := &AgentInput{
		JobDescription:   "test",
		StructuredResume: &model.ResumeResult{Skills: []string{"Go"}},
		PortfolioTexts:   []string{"   ", "\t", "\n"},
	}

	output, err := agent.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.TechReview == nil {
		t.Fatal("expected tech review result, got nil")
	}
	if !output.TechReview.NoMaterial {
		t.Error("expected NoMaterial to be true for all-whitespace portfolio")
	}
}

func TestTechReviewAgent_MissingResume(t *testing.T) {
	agent := NewTechReviewAgent(llm.NewMockClient([]string{}))

	input := &AgentInput{
		JobDescription: "test",
		PortfolioTexts: []string{"some code"},
	}

	_, err := agent.Evaluate(context.Background(), input)
	if err == nil {
		t.Fatal("expected error for missing structured resume, got nil")
	}
}
