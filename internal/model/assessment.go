package model

// ResumeResult 是 Resume Agent 的输出
type ResumeResult struct {
	Skills      []string        `json:"skills"`
	Experience  []ExperienceItem `json:"experience"`
	Education   string          `json:"education"`
	MatchScore  int             `json:"match_score"`  // 0-100
	Highlights  []string        `json:"highlights"`   // 亮点
	Concerns    []string        `json:"concerns"`     // 疑点/模糊表述
	VaguePoints []string        `json:"vague_points"` // 需要面试确认的模糊表述
}

type ExperienceItem struct {
	Title      string   `json:"title"`
	Company    string   `json:"company"`
	Duration   string   `json:"duration"`
	Highlights []string `json:"highlights"`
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

// CandidateAssessment 是一个候选人全部评估的汇总
type CandidateAssessment struct {
	CandidateName string             `json:"candidate_name"`
	Resume        *ResumeResult      `json:"resume,omitempty"`
	Interview     *InterviewResult   `json:"interview,omitempty"`
	TechReview    *TechReviewResult  `json:"tech_review,omitempty"`
	Errors        []string           `json:"errors,omitempty"` // 评估过程中的错误
}
