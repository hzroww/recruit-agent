package model

// ResumeResult 是 Resume Agent 的输出
type ResumeResult struct {
	Skills          []string         `json:"skills"`
	Experience      []ExperienceItem `json:"experience"`
	Education       string           `json:"education"`
	DimensionScores []DimensionScore `json:"dimension_scores"`
	MatchScore      float64          `json:"match_score"` // 代码计算的加权分
	Highlights      []string         `json:"highlights"`  // 亮点
	Concerns        []string         `json:"concerns"`    // 疑点/模糊表述
	VaguePoints     []string         `json:"vague_points"` // 需要面试确认的模糊表述
}

type ExperienceItem struct {
	Title      string   `json:"title"`
	Company    string   `json:"company"`
	Duration   string   `json:"duration"`
	Highlights []string `json:"highlights"`
}

// DimensionScore LLM 对单个维度的打分
type DimensionScore struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Score int    `json:"score"` // 0-100
}

// ScoringDimension JD Analysis Agent 输出的单个评分维度
type ScoringDimension struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Weight      float64 `json:"weight"`
	Description string  `json:"description"`
	Rubric      string  `json:"rubric"`
}

// JobScoringConfig 岗位的评分配置
type JobScoringConfig struct {
	Dimensions []ScoringDimension `json:"dimensions"`
	AnalyzedAt string             `json:"analyzed_at"`
}

// InterviewResult 是 Interview Agent 的输出
type InterviewResult struct {
	TechQuestions     []Question `json:"tech_questions"`     // 技术题，按能力分级
	BehaviorQuestions []Question `json:"behavior_questions"` // 行为题，针对疑点/亮点
	ScoreDimensions   []string   `json:"score_dimensions"`   // 面试评分维度
}

type Question struct {
	Category string `json:"category"` // 如 "系统设计", "团队协作"
	Question string `json:"question"`
}

// TechReviewResult 是 Tech Review Agent 的输出
type TechReviewResult struct {
	TechStackMatch      string `json:"tech_stack_match"`      // 匹配度描述
	CodeQuality         string `json:"code_quality"`          // 代码质量评估
	ConsistencyAnalysis string `json:"consistency_analysis"` // 简历声称 vs 实际一致性
	DepthRating         string `json:"depth_rating"`          // 技术深度评级
	NoMaterial          bool   `json:"no_material"`           // 无可评估材料时为 true
}

// DecisionResult Decision Agent 对单个候选人的决策
type DecisionResult struct {
	Rank         int    `json:"rank"`
	FinalTier    string `json:"final_tier"`
	Rationale    string `json:"rationale"`
	OverallScore int    `json:"overall_score"`
	DecidedAt    string `json:"decided_at"`
}

// CandidateAssessment 是一个候选人全部评估的汇总
type CandidateAssessment struct {
	CandidateName string            `json:"candidate_name"`
	Resume        *ResumeResult     `json:"resume,omitempty"`
	Interview     *InterviewResult  `json:"interview,omitempty"`
	TechReview    *TechReviewResult `json:"tech_review,omitempty"`
	Decision      *DecisionResult   `json:"decision,omitempty"`
	Errors        []string          `json:"errors,omitempty"` // 评估过程中的错误
}
