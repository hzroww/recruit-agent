package agent

import (
	"context"

	"muilAgent/internal/model"
)

// Agent 是所有评估 Agent 的统一接口
type Agent interface {
	Name() string
	Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error)
}

// AgentInput 是 Orchestrator 传给 Agent 的输入
type AgentInput struct {
	JobDescription   string                   `json:"job_description"`
	ResumeText       string                   `json:"resume_text,omitempty"`
	StructuredResume *model.ResumeResult      `json:"structured_resume,omitempty"`
	PortfolioTexts   []string                 `json:"portfolio_texts,omitempty"`
	Dimensions       []model.ScoringDimension `json:"dimensions,omitempty"`
}

// AgentOutput 是 Agent 返回的统一输出
type AgentOutput struct {
	AgentName  string                   `json:"agent_name"`
	Resume     *model.ResumeResult      `json:"resume,omitempty"`
	Interview  *model.InterviewResult   `json:"interview,omitempty"`
	TechReview *model.TechReviewResult  `json:"tech_review,omitempty"`
	Report     *model.Report            `json:"report,omitempty"`
	Error      string                   `json:"error,omitempty"`
}
