package model

type Report struct {
	JobTitle        string         `json:"job_title"`
	JobType         JobType        `json:"job_type"`
	DecisionPending bool           `json:"decision_pending"`
	Rankings        []Ranking      `json:"rankings"`
	Recommendation  Recommendation `json:"recommendation"`
}

type Ranking struct {
	Rank            int            `json:"rank"`
	Name            string         `json:"name"`
	Scores          ScoreBreakdown `json:"scores"`
	Tier            string         `json:"tier"` // "first", "second", "third"
	Rationale       string         `json:"rationale"`
	Strengths       []string       `json:"strengths"`
	Risks           []string       `json:"risks"`
	InterviewFocus  []string       `json:"interview_focus"`
	CustomQuestions []Question     `json:"custom_questions"`
}

type ScoreBreakdown struct {
	ResumeMatch     float64          `json:"resume_match"`
	DimensionScores []DimensionScore `json:"dimension_scores"`
	TechDepth       string           `json:"tech_depth,omitempty"`
	Overall         int              `json:"overall"`
}

type Recommendation struct {
	FirstTier  []string `json:"first_tier"`
	SecondTier []string `json:"second_tier"`
	ThirdTier  []string `json:"third_tier"`
	Summary    string   `json:"summary"`
}
