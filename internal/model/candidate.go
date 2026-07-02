package model

type JobType string

const (
	JobTypeTech    JobType = "tech"
	JobTypeNonTech JobType = "non-tech"
)

type Job struct {
	Title       string  `json:"title"`
	Type        JobType `json:"type"`
	Description string  `json:"description"`
}

type Candidate struct {
	Name           string   `json:"name"`
	ResumeText     string   `json:"resume_text"`
	PortfolioTexts []string `json:"portfolio_texts,omitempty"` // 用户粘贴的代码/README 文本
}

type EvaluateRequest struct {
	Job        Job         `json:"job"`
	Candidates []Candidate `json:"candidates"`
}
