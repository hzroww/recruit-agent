package agent

import (
	"context"
	"testing"

	"muilAgent/internal/llm"
)

func TestResumeAgent_Success(t *testing.T) {
	mockResp := `{
		"skills": ["Go", "Docker"],
		"experience": [
			{"title": "后端开发", "company": "ABC科技", "duration": "2020-2023", "highlights": ["主导系统重构"]}
		],
		"education": "本科",
		"match_score": 85,
		"highlights": ["5年Go经验"],
		"concerns": ["经历空白期"],
		"vague_points": ["未说明团队规模"]
	}`

	mock := llm.NewMockClient([]string{mockResp})
	agent := NewResumeAgent(mock)

	input := &AgentInput{
		JobDescription: "负责核心API设计与实现，要求5年以上Go经验",
		ResumeText:     "张三，10年工作经验，精通Go语言开发",
	}

	output, err := agent.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.Resume == nil {
		t.Fatal("expected resume result, got nil")
	}
	if output.Resume.MatchScore != 85 {
		t.Errorf("expected match_score 85, got %v", output.Resume.MatchScore)
	}
	if len(output.Resume.Skills) != 2 {
		t.Errorf("expected 2 skills, got %d", len(output.Resume.Skills))
	}
}

func TestResumeAgent_EmptyInput(t *testing.T) {
	agent := NewResumeAgent(llm.NewMockClient([]string{}))
	input := &AgentInput{JobDescription: "test", ResumeText: "   "}

	_, err := agent.Evaluate(context.Background(), input)
	if err == nil {
		t.Fatal("expected error for empty resume, got nil")
	}
}

func TestExtractJSON(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{`{"a":1}`, `{"a":1}`},
		{"```json\n{\"a\":1}\n```", `{"a":1}`},
		{"```\n{\"a\":1}\n```", `{"a":1}`},
	}
	for _, tt := range tests {
		got := extractJSON(tt.input)
		if got != tt.expected {
			t.Errorf("extractJSON(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}
