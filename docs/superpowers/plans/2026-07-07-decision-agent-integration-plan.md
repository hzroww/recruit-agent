# Decision Agent 接入与维度化评分 — 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 将评分从单一 LLM `match_score` 改为维度化评分 + 用户触发的 Decision Agent 综合决策。

**Architecture:** JD Analysis Agent 分析岗位生成维度+权重 → Resume Agent 按维度打分 → 代码加权计算 → 用户点击按钮 → Decision Agent 综合所有候选人数据输出梯队排名。

**Tech Stack:** Go 1.22+, GORM + datatypes, MySQL, Vue 3 + Element Plus, TypeScript

## Global Constraints

- 维度 ID 使用 snake_case，LLM 生成后不可变
- 权重由 LLM 自由分配，代码归一化确保和为 1.0
- `tier` 在 Decision Agent 运行前为 `"pending"`（或数据库默认空字符串）
- `GET /report` 始终返回 rankings（未决策时按 weighted overall_score 排序）
- Decision Agent 不修改 `assessment` 原始数据，只写 `decision` 字段和 `tier`

---

### Task 1: Internal model types — 新增 DimensionScore、ScoringDimension、DecisionResult

**Files:**
- Modify: `internal/model/assessment.go`
- Modify: `internal/model/report.go`

**Interfaces:**
- Produces: `DimensionScore`, `ScoringDimension`, `JobScoringConfig`, `DecisionResult`, updated `ResumeResult` (`float64 MatchScore` + `DimensionScores`), updated `CandidateAssessment` (+`Decision`), updated `Report` (+`DecisionPending`), updated `Ranking` (+`Rationale`), updated `ScoreBreakdown` (+`DimensionScores`, `float64 ResumeMatch`)

- [ ] **Step 1: Replace `internal/model/assessment.go`**

```go
package model

// ResumeResult 是 Resume Agent 的输出
type ResumeResult struct {
	Skills          []string         `json:"skills"`
	Experience      []ExperienceItem `json:"experience"`
	Education       string           `json:"education"`
	DimensionScores []DimensionScore `json:"dimension_scores"`
	MatchScore      float64          `json:"match_score"` // 代码计算的加权分
	Highlights      []string         `json:"highlights"`
	Concerns        []string         `json:"concerns"`
	VaguePoints     []string         `json:"vague_points"`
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
	TechQuestions     []Question `json:"tech_questions"`
	BehaviorQuestions []Question `json:"behavior_questions"`
	ScoreDimensions   []string   `json:"score_dimensions"`
}

type Question struct {
	Category string `json:"category"`
	Question string `json:"question"`
}

// TechReviewResult 是 Tech Review Agent 的输出
type TechReviewResult struct {
	TechStackMatch      string `json:"tech_stack_match"`
	CodeQuality         string `json:"code_quality"`
	ConsistencyAnalysis string `json:"consistency_analysis"`
	DepthRating         string `json:"depth_rating"`
	NoMaterial          bool   `json:"no_material"`
}

// DecisionResult Decision Agent 对单个候选人的决策
type DecisionResult struct {
	Rank         int    `json:"rank"`
	FinalTier    string `json:"final_tier"`
	Rationale    string `json:"rationale"`
	OverallScore int    `json:"overall_score"`
	DecidedAt    string `json:"decided_at"`
}

// CandidateAssessment 候选人全部评估的汇总
type CandidateAssessment struct {
	CandidateName string             `json:"candidate_name"`
	Resume        *ResumeResult      `json:"resume,omitempty"`
	Interview     *InterviewResult   `json:"interview,omitempty"`
	TechReview    *TechReviewResult  `json:"tech_review,omitempty"`
	Decision      *DecisionResult    `json:"decision,omitempty"`
	Errors        []string           `json:"errors,omitempty"`
}
```

- [ ] **Step 2: Replace `internal/model/report.go`**

```go
package model

type Report struct {
	JobTitle        string         `json:"job_title"`
	JobType         JobType        `json:"job_type"`
	DecisionPending bool           `json:"decision_pending"`
	Rankings        []Ranking      `json:"rankings"`
	Recommendation  Recommendation `json:"recommendation"`
}

type Ranking struct {
	Rank            int              `json:"rank"`
	Name            string           `json:"name"`
	Scores          ScoreBreakdown   `json:"scores"`
	Tier            string           `json:"tier"`
	Rationale       string           `json:"rationale"`
	Strengths       []string         `json:"strengths"`
	Risks           []string         `json:"risks"`
	InterviewFocus  []string         `json:"interview_focus"`
	CustomQuestions []Question       `json:"custom_questions"`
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
```

- [ ] **Step 3: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./internal/model/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/model/assessment.go internal/model/report.go
git commit -m "feat: add DimensionScore, ScoringDimension, DecisionResult; update ResumeResult and Report"
```

---

### Task 2: Backend DB models — ScoringConfig、Decision 字段

**Files:**
- Modify: `backend/internal/model/job.go`
- Modify: `backend/internal/model/candidate.go`

**Interfaces:**
- Produces: `JobModel.ScoringConfig` (datatypes.JSON), `JobModel.ScoringReady` (bool), `CandidateModel.Decision` (datatypes.JSON)

- [ ] **Step 1: Replace `backend/internal/model/job.go`**

```go
package model

import (
	"time"

	"gorm.io/datatypes"
)

type JobModel struct {
	ID               uint           `gorm:"primaryKey" json:"id"`
	UserID           uint           `gorm:"index;not null" json:"user_id"`
	Title            string         `gorm:"size:255;not null" json:"title"`
	Type             string         `gorm:"size:16;not null" json:"type"`
	Description      string         `gorm:"type:text;not null" json:"description"`
	Requirements     string         `gorm:"type:text" json:"requirements,omitempty"`
	Responsibilities string         `gorm:"type:text" json:"responsibilities,omitempty"`
	ScoringConfig    datatypes.JSON `gorm:"type:json" json:"scoring_config"`
	ScoringReady     bool           `gorm:"default:false" json:"scoring_ready"`
	CreatedAt        time.Time      `json:"created_at"`
	CandidateCount   int            `gorm:"-" json:"candidate_count"`
}

func (JobModel) TableName() string { return "jobs" }

type CreateJobRequest struct {
	Title            string `json:"title"`
	Type             string `json:"type"`
	Description      string `json:"description"`
	Requirements     string `json:"requirements,omitempty"`
	Responsibilities string `json:"responsibilities,omitempty"`
}
```

- [ ] **Step 2: Replace `backend/internal/model/candidate.go`**

```go
package model

import (
	"time"

	"gorm.io/datatypes"
)

type CandidateModel struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	JobID        uint           `gorm:"index;not null" json:"job_id"`
	Name         string         `gorm:"size:128;not null" json:"name"`
	ResumeText   string         `gorm:"type:mediumtext;not null" json:"-"`
	FileName     string         `gorm:"size:255" json:"file_name"`
	Status       string         `gorm:"size:16;default:pending" json:"status"`
	OverallScore *int           `json:"overall_score"`
	Tier         string         `gorm:"size:16" json:"tier"`
	Assessment   datatypes.JSON `gorm:"type:json" json:"assessment"`
	Decision     datatypes.JSON `gorm:"type:json" json:"decision"`
	ErrorMessage string         `gorm:"type:text" json:"-"`
	CreatedAt    time.Time      `json:"uploaded_at"`
	UpdatedAt    time.Time      `json:"-"`
}

func (CandidateModel) TableName() string { return "candidates" }

type CreateCandidateRequest struct {
	Name       string `json:"name"`
	ResumeText string `json:"resume_text"`
}
```

- [ ] **Step 3: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./backend/internal/model/...
```

- [ ] **Step 4: Commit**

```bash
git add backend/internal/model/job.go backend/internal/model/candidate.go
git commit -m "feat: add ScoringConfig/ScoringReady to JobModel, Decision to CandidateModel"
```

---

### Task 3: AgentInput — 新增 Dimensions 字段

**Files:**
- Modify: `internal/agent/agent.go`

**Interfaces:**
- Produces: `AgentInput.Dimensions` (used by Resume Agent in Task 5)

- [ ] **Step 1: Edit `internal/agent/agent.go` — add Dimensions to AgentInput**

Change `AgentInput` struct to:

```go
type AgentInput struct {
	JobDescription   string                   `json:"job_description"`
	ResumeText       string                   `json:"resume_text,omitempty"`
	StructuredResume *model.ResumeResult      `json:"structured_resume,omitempty"`
	PortfolioTexts   []string                 `json:"portfolio_texts,omitempty"`
	Dimensions       []model.ScoringDimension `json:"dimensions,omitempty"`
}
```

Rest of file unchanged.

- [ ] **Step 2: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./internal/agent/...
```

- [ ] **Step 3: Commit**

```bash
git add internal/agent/agent.go
git commit -m "feat: add Dimensions field to AgentInput"
```

---

### Task 4: JD Analysis Agent — prompt + agent 实现

**Files:**
- Create: `internal/llm/prompts/jd_analysis_system.txt`
- Create: `internal/agent/jdanalyzer.go`

**Interfaces:**
- Consumes: `llm.LLMClient`
- Produces: `JDAnalysisAgent.Analyze(ctx, jobDesc) (*model.JobScoringConfig, error)`

- [ ] **Step 1: Create `internal/llm/prompts/jd_analysis_system.txt`**

```
你是一位资深招聘策略顾问，专门负责分析岗位描述（JD），制定简历评估标准。

根据岗位描述（标题、类型、描述、要求、职责），制定 3~8 个评分维度和权重。

要求：
1. 维度应覆盖简历的方方面面：岗位匹配度、项目经验深度、工作经验/实习、学历优势、技术栈广度、竞赛/开源贡献、管理/领导力等
2. 根据岗位特点选择最相关的维度。算法岗应重视竞赛/论文，管理岗应重视团队领导力
3. 每个维度必须包含：
   - id: snake_case 英文标识符（如 "algorithm_experience"），用于后续对齐，不可变
   - name: 中文展示名（如 "算法竞赛经验"）
   - weight: 权重（浮点数），根据岗位侧重点自由分配，不要求和为 1.0（代码归一化）
   - description: 衡量什么的详细说明，指导简历评分
   - rubric: 0-100 分的打分锚点，如 "无相关经验:0-20, 了解基础:21-40, 有实践经验:41-60, 丰富经验:61-80, 行业顶尖:81-100"
4. 权重应反映岗位的真实侧重点，而非平均分配

输出严格的 JSON，不包含其他文字：
{
  "dimensions": [
    {
      "id": "recommendation_experience",
      "name": "推荐系统实战经验",
      "weight": 0.30,
      "description": "候选人在推荐系统领域的实际项目经验深度",
      "rubric": "无相关经验:0-20, 了解基本概念:21-40, 参与过推荐项目:41-60, 独立负责核心模块:61-80, 主导大型推荐系统:81-100"
    }
  ]
}
```

- [ ] **Step 2: Create `internal/agent/jdanalyzer.go`**

```go
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

type JDAnalysisAgent struct {
	client llm.LLMClient
}

func NewJDAnalysisAgent(client llm.LLMClient) *JDAnalysisAgent {
	return &JDAnalysisAgent{client: client}
}

func (a *JDAnalysisAgent) Name() string { return "JDAnalysisAgent" }

func (a *JDAnalysisAgent) Analyze(ctx context.Context, jobDesc string) (*model.JobScoringConfig, error) {
	if strings.TrimSpace(jobDesc) == "" {
		return nil, fmt.Errorf("job description is empty")
	}
	systemPrompt, err := llm.LoadPrompt("jd_analysis_system.txt")
	if err != nil {
		return nil, fmt.Errorf("load prompt: %w", err)
	}
	resp, err := a.client.Chat(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: jobDesc},
	})
	if err != nil {
		return nil, fmt.Errorf("llm call: %w", err)
	}
	var config model.JobScoringConfig
	if err := json.Unmarshal([]byte(extractJSON(resp)), &config); err != nil {
		return nil, fmt.Errorf("parse response: %w\nraw: %s", err, resp)
	}
	if len(config.Dimensions) == 0 {
		return nil, fmt.Errorf("no dimensions returned")
	}
	config.AnalyzedAt = time.Now().UTC().Format(time.RFC3339)
	return &config, nil
}
```

- [ ] **Step 3: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./internal/agent/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/llm/prompts/jd_analysis_system.txt internal/agent/jdanalyzer.go
git commit -m "feat: add JD Analysis Agent for dimension + weight generation"
```

---

### Task 5: Resume Agent — 维度化评分 + 加权计算

**Files:**
- Modify: `internal/llm/prompts/resume_system.txt`
- Modify: `internal/agent/resume.go`

**Interfaces:**
- Consumes: `AgentInput` with `Dimensions`
- Produces: `ResumeResult` with `DimensionScores` + code-computed `MatchScore`

- [ ] **Step 1: Replace `internal/llm/prompts/resume_system.txt`**

```
你是一位资深招聘专家，专门负责解析和评估简历。

任务：
1. 从简历中提取结构化信息（技能、工作经历、教育背景）
2. 针对给定的评分维度，逐项打分（0-100 分）
3. 标记亮点（突出成就、稀缺技能）和疑点（空白期、模糊表述、矛盾）

评分指导：
- 你会收到评分维度列表（含 id、name、description、rubric）
- 根据 rubric 锚点给出 0-100 分数，区分度要明显
- dimension_scores 中每项的 id 必须使用维度列表中的 id（用于对齐）
- name 可微调复述，仅展示用

输出严格的 JSON：
{
  "skills": ["技能1"],
  "experience": [
    {"title": "职位", "company": "公司", "duration": "时间段", "highlights": ["成就"]}
  ],
  "education": "学历",
  "dimension_scores": [
    {"id": "recommendation_experience", "name": "推荐系统实战经验", "score": 85}
  ],
  "highlights": ["亮点"],
  "concerns": ["疑点"],
  "vague_points": ["模糊表述"]
}
```

- [ ] **Step 2: Replace `internal/agent/resume.go`**

```go
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

type ResumeAgent struct {
	client llm.LLMClient
}

func NewResumeAgent(client llm.LLMClient) *ResumeAgent {
	return &ResumeAgent{client: client}
}

func (a *ResumeAgent) Name() string { return "ResumeAgent" }

func (a *ResumeAgent) Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error) {
	if strings.TrimSpace(input.ResumeText) == "" {
		return nil, fmt.Errorf("resume text is empty")
	}

	systemPrompt, err := llm.LoadPrompt("resume_system.txt")
	if err != nil {
		return nil, fmt.Errorf("load prompt: %w", err)
	}

	userMsg := fmt.Sprintf("岗位描述：\n%s", input.JobDescription)
	if len(input.Dimensions) > 0 {
		dimJSON, _ := json.MarshalIndent(input.Dimensions, "", "  ")
		userMsg += fmt.Sprintf("\n\n评分维度：\n%s", string(dimJSON))
	}
	userMsg += fmt.Sprintf("\n\n候选人简历：\n%s", input.ResumeText)

	resp, err := a.client.Chat(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userMsg},
	})
	if err != nil {
		return nil, fmt.Errorf("llm call: %w", err)
	}

	var result model.ResumeResult
	if err := json.Unmarshal([]byte(extractJSON(resp)), &result); err != nil {
		return nil, fmt.Errorf("parse response: %w\nraw response: %s", err, resp)
	}

	if len(input.Dimensions) > 0 {
		result.MatchScore = computeWeightedScore(result.DimensionScores, input.Dimensions)
	}

	return &AgentOutput{AgentName: a.Name(), Resume: &result}, nil
}

func computeWeightedScore(scores []model.DimensionScore, dimensions []model.ScoringDimension) float64 {
	weightMap := make(map[string]float64)
	totalWeight := 0.0
	for _, d := range dimensions {
		totalWeight += d.Weight
	}
	if totalWeight == 0 {
		return 0
	}
	for _, d := range dimensions {
		weightMap[d.ID] = d.Weight / totalWeight
	}
	var total float64
	for _, s := range scores {
		if w, ok := weightMap[s.ID]; ok {
			total += float64(s.Score) * w
		}
	}
	return math.Round(total*10) / 10
}

func extractJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```json") {
		raw = strings.TrimPrefix(raw, "```json")
	} else if strings.HasPrefix(raw, "```") {
		raw = strings.TrimPrefix(raw, "```")
	}
	if strings.HasSuffix(raw, "```") {
		raw = strings.TrimSuffix(raw, "```")
	}
	raw = strings.TrimSpace(raw)
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start != -1 && end != -1 && end > start {
		raw = raw[start : end+1]
	}
	return raw
}
```

- [ ] **Step 3: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./internal/agent/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/llm/prompts/resume_system.txt internal/agent/resume.go
git commit -m "feat: revamp Resume Agent for dimension-based scoring"
```

---

### Task 6: Decision Agent — prompt + 实现更新

**Files:**
- Modify: `internal/llm/prompts/decision_system.txt`
- Modify: `internal/agent/decision.go`

**Interfaces:**
- Produces: `Report` with `rationale` per ranking + `DecisionPending = false`

- [ ] **Step 1: Replace `internal/llm/prompts/decision_system.txt`**

```
你是一位招聘决策顾问，综合所有面试评估结果做最终招聘建议。

输入：
- 岗位信息（名称、类型、描述、评分维度及权重）
- 所有候选人的完整评估：维度打分、加权总分、技术审核（技术栈匹配、代码质量、一致性、深度评级）、面试策略（评分维度、技术题、行为题）、简历亮点和疑点

任务：
1. 横向比较所有候选人，结合技术审核真实性验证和面试策略覆盖范围
2. 给出综合排名和梯队：
   - first: 建议立即面试（综合优秀，技术审核无重大问题）
   - second: 可面试但需重点验证（有亮点但有疑点）
   - third: 不推荐继续（差距大或技术审核发现严重不一致）
3. 每位候选人写 rationale（决策理由，80 字内）
4. 给出 overall_score（0-100）
5. 输出 recommendation.summary

输出严格的 JSON：
{
  "rankings": [
    {
      "name": "候选人",
      "rank": 1,
      "tier": "first",
      "rationale": "决策理由",
      "overall_score": 92,
      "strengths": ["优势"],
      "risks": ["风险"],
      "interview_focus": ["面试重点"],
      "custom_questions": [{"category": "分类", "question": "问题"}]
    }
  ],
  "recommendation": {
    "first_tier": ["姓名"],
    "second_tier": [],
    "third_tier": [],
    "summary": "总体建议"
  }
}
```

- [ ] **Step 2: Replace `internal/agent/decision.go`**

```go
package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

type DecisionAgent struct {
	client llm.LLMClient
}

func NewDecisionAgent(client llm.LLMClient) *DecisionAgent {
	return &DecisionAgent{client: client}
}

func (a *DecisionAgent) Name() string { return "DecisionAgent" }

func (a *DecisionAgent) Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error) {
	systemPrompt, err := llm.LoadPrompt("decision_system.txt")
	if err != nil {
		return nil, fmt.Errorf("load prompt: %w", err)
	}

	userMsg := fmt.Sprintf("岗位信息：\n%s\n\n所有候选人的完整评估数据：\n%s",
		input.JobDescription, input.ResumeText)

	resp, err := a.client.Chat(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userMsg},
	})
	if err != nil {
		return nil, fmt.Errorf("llm call: %w", err)
	}

	var report model.Report
	if err := json.Unmarshal([]byte(extractJSON(resp)), &report); err != nil {
		return nil, fmt.Errorf("parse response: %w\nraw: %s", err, resp)
	}

	report.DecisionPending = false
	return &AgentOutput{AgentName: a.Name(), Report: &report}, nil
}
```

- [ ] **Step 3: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./internal/agent/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/llm/prompts/decision_system.txt internal/agent/decision.go
git commit -m "feat: update Decision Agent for dimension-aware input with rationale output"
```

---

### Task 7: Orchestrator — EvaluateSingle 接受 dimensions + 新增 MakeDecision

**Files:**
- Modify: `internal/orchestrator/orchestrator.go`

**Interfaces:**
- Consumes: `decisionAgent`, `agent.AgentInput`
- Produces: `EvaluateSingle(ctx, job, candidate, dimensions)` → accepts dimensions; `MakeDecision(ctx, job, assessments)` → `(*model.Report, error)`

- [ ] **Step 1: Update `EvaluateSingle` and `evaluateCandidate` signatures**

Change `EvaluateSingle` and `evaluateCandidate` to accept `dimensions []model.ScoringDimension`:

```go
// EvaluateSingle evaluates a single candidate without running the Decision Agent.
func (o *Orchestrator) EvaluateSingle(
	ctx context.Context, job *model.Job, candidate *model.Candidate,
	dimensions []model.ScoringDimension,
) *model.CandidateAssessment {
	return o.evaluateCandidate(ctx, job, candidate, job.Type == model.JobTypeTech, dimensions)
}
```

Update `evaluateCandidate` signature and pass dimensions into resumeInput:

```go
func (o *Orchestrator) evaluateCandidate(
	ctx context.Context, job *model.Job, candidate *model.Candidate,
	isTech bool, dimensions []model.ScoringDimension,
) *model.CandidateAssessment {
	assessment := &model.CandidateAssessment{CandidateName: candidate.Name}

	// step 1: Resume Agent (must finish first)
	resumeInput := &agent.AgentInput{
		JobDescription: job.Description,
		ResumeText:     candidate.ResumeText,
		Dimensions:     dimensions,
	}
	// ... rest unchanged
```

- [ ] **Step 2: Add `MakeDecision` method to orchestrator**

Add after `EvaluateSingle`:

```go
// MakeDecision calls the Decision Agent to produce final rankings and tiers.
func (o *Orchestrator) MakeDecision(
	ctx context.Context,
	job *model.Job,
	assessments []*model.CandidateAssessment,
) (*model.Report, error) {
	valid := make([]*model.CandidateAssessment, 0, len(assessments))
	for _, a := range assessments {
		if a != nil && a.Resume != nil {
			valid = append(valid, a)
		}
	}
	if len(valid) == 0 {
		return nil, fmt.Errorf("no valid candidate assessments")
	}

	type decisionPayload struct {
		Job        model.Job                     `json:"job"`
		Dimensions []model.ScoringDimension      `json:"dimensions,omitempty"`
		Candidates []*model.CandidateAssessment   `json:"candidates"`
	}
	payload := decisionPayload{Job: *job, Candidates: valid}

	allJSON, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal assessments: %w", err)
	}

	out, err := o.decisionAgent.Evaluate(ctx, &agent.AgentInput{
		JobDescription: job.Description,
		ResumeText:     string(allJSON),
	})
	if err != nil {
		return nil, fmt.Errorf("decision agent: %w", err)
	}

	if out.Report == nil {
		return &model.Report{
			JobTitle:        job.Title,
			JobType:         job.Type,
			DecisionPending: true,
		}, nil
	}

	out.Report.JobTitle = job.Title
	out.Report.JobType = job.Type
	out.Report.DecisionPending = false
	return out.Report, nil
}
```

Ensure imports include `"encoding/json"` and `"fmt"`.

- [ ] **Step 3: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./internal/orchestrator/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/orchestrator/orchestrator.go
git commit -m "feat: add dimensions param to EvaluateSingle, add MakeDecision method"
```

---

### Task 8: Backend Handler — 注入 JDAnalysisAgent + evaluator 更新

**Files:**
- Modify: `backend/internal/api/handler_auth.go` (Handler struct)
- Modify: `backend/internal/api/router.go` (NewRouter)
- Modify: `backend/internal/api/evaluator.go`
- Modify: `backend/main.go` (wire up JDAnalysisAgent)

**Interfaces:**
- Produces: `Handler.jdAgent`, `analyzeJD()`, updated `evaluateAsync()` with dimensions

- [ ] **Step 1: Add `jdAgent` to Handler struct**

In `backend/internal/api/handler_auth.go`:

```go
type Handler struct {
	db      *gorm.DB
	orch    *orchestrator.Orchestrator
	jdAgent *agent.JDAnalysisAgent
}
```

Add import for `"muilAgent/internal/agent"`.

- [ ] **Step 2: Update `NewRouter` to accept jdAgent**

In `backend/internal/api/router.go`:

```go
func NewRouter(db *gorm.DB, orch *orchestrator.Orchestrator, jdAgent *agent.JDAnalysisAgent) http.Handler {
	h := &Handler{
		db:      db,
		orch:    orch,
		jdAgent: jdAgent,
	}
	// ... rest unchanged
```

Add import for `"muilAgent/internal/agent"`.

- [ ] **Step 3: Update `backend/main.go`**

```go
jdAnalysisAgent := agent.NewJDAnalysisAgent(llmClient)
// ...
router := api.NewRouter(database, orch, jdAnalysisAgent)
```

- [ ] **Step 4: Replace `backend/internal/api/evaluator.go`**

```go
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"

	agentmodel "muilAgent/internal/model"
	"muilAgent/internal/orchestrator"
	backendmodel "muilAgent/backend/internal/model"
	"muilAgent/internal/agent"
)

func analyzeJD(db *gorm.DB, jdAgent *agent.JDAnalysisAgent, jobID uint) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[jd-analysis] panic job %d: %v", jobID, r)
			}
		}()
		time.Sleep(100 * time.Millisecond)

		var job backendmodel.JobModel
		if err := db.First(&job, jobID).Error; err != nil {
			log.Printf("[jd-analysis] job %d not found: %v", jobID, err)
			return
		}

		desc := fmt.Sprintf("岗位名称：%s\n岗位类型：%s\n岗位描述：\n%s",
			job.Title, job.Type, job.Description)
		if job.Requirements != "" {
			desc += "\n\n岗位要求：\n" + job.Requirements
		}
		if job.Responsibilities != "" {
			desc += "\n\n岗位职责：\n" + job.Responsibilities
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		config, err := jdAgent.Analyze(ctx, desc)
		if err != nil {
			log.Printf("[jd-analysis] job %d analysis failed: %v", jobID, err)
			return
		}

		configJSON, _ := json.Marshal(config)
		db.Model(&job).Updates(map[string]interface{}{
			"scoring_config": configJSON,
			"scoring_ready":  true,
		})
		log.Printf("[jd-analysis] job %d completed, %d dimensions", jobID, len(config.Dimensions))
	}()
}

func evaluateAsync(db *gorm.DB, orch *orchestrator.Orchestrator, candidateID uint) {
	go func() {
		var candidate backendmodel.CandidateModel
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[evaluator] panic candidate %d: %v", candidateID, r)
				db.Model(&candidate).Updates(map[string]interface{}{
					"status": "failed", "error_message": fmt.Sprintf("panic: %v", r),
				})
			}
		}()
		time.Sleep(100 * time.Millisecond)

		if err := db.First(&candidate, candidateID).Error; err != nil {
			log.Printf("[evaluator] candidate %d not found: %v", candidateID, err)
			return
		}

		var job backendmodel.JobModel
		if err := db.First(&job, candidate.JobID).Error; err != nil {
			log.Printf("[evaluator] job %d not found: %v", candidate.JobID, err)
			return
		}

		db.Model(&candidate).Update("status", "analyzing")

		desc := job.Description
		if job.Requirements != "" {
			desc += "\n\nRequirements:\n" + job.Requirements
		}
		if job.Responsibilities != "" {
			desc += "\n\nResponsibilities:\n" + job.Responsibilities
		}
		agentJob := &agentmodel.Job{
			Title: job.Title, Type: agentmodel.JobType(job.Type), Description: desc,
		}
		agentCandidate := &agentmodel.Candidate{
			Name: candidate.Name, ResumeText: candidate.ResumeText, PortfolioTexts: []string{},
		}

		var dimensions []agentmodel.ScoringDimension
		if job.ScoringConfig != nil {
			var config agentmodel.JobScoringConfig
			if err := json.Unmarshal(job.ScoringConfig, &config); err == nil {
				dimensions = config.Dimensions
			}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		assessment := orch.EvaluateSingle(ctx, agentJob, agentCandidate, dimensions)

		assessmentJSON, _ := json.Marshal(assessment)

		overallScore := 0
		if assessment.Resume != nil {
			overallScore = int(assessment.Resume.MatchScore)
		}
		// tier 不在此处设定

		if len(assessment.Errors) > 0 {
			errMsg := ""
			for _, e := range assessment.Errors {
				errMsg += e + "; "
			}
			db.Model(&candidate).Updates(map[string]interface{}{
				"status": "failed", "error_message": errMsg,
			})
			return
		}

		db.Model(&candidate).Updates(map[string]interface{}{
			"status": "completed", "overall_score": overallScore, "assessment": assessmentJSON,
		})
		log.Printf("[evaluator] candidate %d (%s) completed, score=%d", candidateID, candidate.Name, overallScore)
	}()
}
```

- [ ] **Step 5: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./backend/...
```

Fix any compilation errors (unused imports, missing types).

- [ ] **Step 6: Commit**

```bash
git add backend/internal/api/handler_auth.go backend/internal/api/router.go backend/internal/api/evaluator.go backend/main.go
git commit -m "feat: add JDAnalysisAgent to Handler, update evaluator for dimension-aware scoring"
```

---

### Task 9: handler_jobs + handler_candidates — 触发 JD 分析 + scoring_ready 检查

**Files:**
- Modify: `backend/internal/api/handler_jobs.go`
- Modify: `backend/internal/api/handler_candidates.go`

**Interfaces:**
- Produces: job creation triggers `analyzeJD()`; candidate creation checks `scoring_ready` → 409 if false

- [ ] **Step 1: Update `CreateJob` in `handler_jobs.go`**

Add `analyzeJD(h.db, h.jdAgent, job.ID)` after `writeJSON(w, http.StatusCreated, job)`:

```go
	// 异步分析 JD，生成评分维度
	analyzeJD(h.db, h.jdAgent, job.ID)

	writeJSON(w, http.StatusCreated, job)
```

- [ ] **Step 2: Update `CreateCandidate` in `handler_candidates.go`**

Add scoring_ready check before creating candidate:

```go
	// 检查 JD 分析是否完成
	if !job.ScoringReady {
		writeError(w, http.StatusConflict, "job analysis not ready, please wait")
		return
	}
```

Insert after the job ownership check (after line ~20 where `job` is loaded), before the request body decode.

- [ ] **Step 3: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./backend/...
```

- [ ] **Step 4: Commit**

```bash
git add backend/internal/api/handler_jobs.go backend/internal/api/handler_candidates.go
git commit -m "feat: trigger JD analysis on job create, check scoring_ready on candidate upload"
```

---

### Task 10: handler_decision (new) + handler_report + router

**Files:**
- Create: `backend/internal/api/handler_decision.go`
- Modify: `backend/internal/api/handler_report.go`
- Modify: `backend/internal/api/router.go`

**Interfaces:**
- Produces: `POST /api/v1/jobs/{jobID}/decide`, updated `GET /report`

- [ ] **Step 1: Create `backend/internal/api/handler_decision.go`**

```go
package api

import (
	"encoding/json"
	"net/http"
	"time"

	agentmodel "muilAgent/internal/model"
	backendmodel "muilAgent/backend/internal/model"
)

func (h *Handler) Decide(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	userID := getUserID(r)

	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	if !job.ScoringReady {
		writeError(w, http.StatusBadRequest, "job analysis not complete")
		return
	}

	var candidates []backendmodel.CandidateModel
	h.db.Where("job_id = ? AND status = ?", job.ID, "completed").Find(&candidates)
	if len(candidates) == 0 {
		writeError(w, http.StatusBadRequest, "no completed candidates to decide")
		return
	}

	// 构建 Assessment 列表
	assessments := make([]*agentmodel.CandidateAssessment, 0, len(candidates))
	for _, c := range candidates {
		var a agentmodel.CandidateAssessment
		if err := json.Unmarshal(c.Assessment, &a); err != nil {
			continue
		}
		a.CandidateName = c.Name
		assessments = append(assessments, &a)
	}

	agentJob := &agentmodel.Job{
		Title:       job.Title,
		Type:        agentmodel.JobType(job.Type),
		Description: job.Description,
	}
	if job.Requirements != "" {
		agentJob.Description += "\n\nRequirements:\n" + job.Requirements
	}
	if job.Responsibilities != "" {
		agentJob.Description += "\n\nResponsibilities:\n" + job.Responsibilities
	}

	// 解析维度
	if job.ScoringConfig != nil {
		var config agentmodel.JobScoringConfig
		if err := json.Unmarshal(job.ScoringConfig, &config); err == nil {
			agentJob.Description += "\n评分维度："
			dimJSON, _ := json.Marshal(config.Dimensions)
			agentJob.Description += string(dimJSON)
		}
	}

	ctx := r.Context()
	report, err := h.orch.MakeDecision(ctx, agentJob, assessments)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "decision failed, please retry")
		return
	}

	// 回写每个候选人的 decision 和 tier
	for _, ranking := range report.Rankings {
		for _, c := range candidates {
			if c.Name == ranking.Name {
				decisionResult := agentmodel.DecisionResult{
					Rank:         ranking.Rank,
					FinalTier:    ranking.Tier,
					Rationale:    ranking.Rationale,
					OverallScore: ranking.Scores.Overall,
					DecidedAt:    time.Now().UTC().Format(time.RFC3339),
				}
				decisionJSON, _ := json.Marshal(decisionResult)

				updates := map[string]interface{}{
					"tier":          ranking.Tier,
					"overall_score": ranking.Scores.Overall,
					"decision":      decisionJSON,
				}
				h.db.Model(&c).Updates(updates)

				// 同时更新 assessment 中的 decision 节点
				var a agentmodel.CandidateAssessment
				if err := json.Unmarshal(c.Assessment, &a); err == nil {
					a.Decision = &decisionResult
					updatedAssessment, _ := json.Marshal(a)
					h.db.Model(&c).Update("assessment", updatedAssessment)
				}
				break
			}
		}
	}

	writeJSON(w, http.StatusOK, report)
}
```

- [ ] **Step 2: Update `handler_report.go` — always return rankings**

```go
package api

import (
	"encoding/json"
	"net/http"
	"sort"

	agentmodel "muilAgent/internal/model"
	backendmodel "muilAgent/backend/internal/model"
)

func (h *Handler) GetReport(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	userID := getUserID(r)

	var job backendmodel.JobModel
	if result := h.db.Where("id = ? AND user_id = ?", jobID, userID).First(&job); result.Error != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	var candidates []backendmodel.CandidateModel
	h.db.Where("job_id = ? AND status = ?", job.ID, "completed").Find(&candidates)

	decisionPending := true
	rankings := make([]agentmodel.Ranking, 0)

	for _, c := range candidates {
		// 检查是否已有 decision
		if c.Decision != nil {
			var dr agentmodel.DecisionResult
			if json.Unmarshal(c.Decision, &dr) == nil && dr.FinalTier != "" {
				decisionPending = false
			}
		}
	}

	for _, c := range candidates {
		var assessment agentmodel.CandidateAssessment
		if err := json.Unmarshal(c.Assessment, &assessment); err != nil {
			continue
		}

		var dr *agentmodel.DecisionResult
		if c.Decision != nil {
			var d agentmodel.DecisionResult
			if err := json.Unmarshal(c.Decision, &d); err == nil && d.FinalTier != "" {
				dr = &d
			}
		}

		score := 0
		tier := "pending"
		rationale := ""
		rank := 0

		if dr != nil {
			score = dr.OverallScore
			tier = dr.FinalTier
			rationale = dr.Rationale
			rank = dr.Rank
		} else if c.OverallScore != nil {
			score = *c.OverallScore
		}

		techDepth := ""
		if assessment.TechReview != nil {
			techDepth = assessment.TechReview.DepthRating
		}

		strengths := safeSlice(assessment.Resume, func(r *agentmodel.ResumeResult) []string { return r.Highlights })
		risks := safeSlice(assessment.Resume, func(r *agentmodel.ResumeResult) []string { return r.Concerns })
		focus := safeSlice(assessment.Interview, func(iv *agentmodel.InterviewResult) []string { return iv.ScoreDimensions })

		var dimensionScores []agentmodel.DimensionScore
		resumeMatch := float64(score)
		if assessment.Resume != nil {
			dimensionScores = assessment.Resume.DimensionScores
			resumeMatch = assessment.Resume.MatchScore
		}
		if dimensionScores == nil {
			dimensionScores = []agentmodel.DimensionScore{}
		}

		var questions []agentmodel.Question
		if assessment.Interview != nil {
			questions = append(questions, assessment.Interview.TechQuestions...)
			questions = append(questions, assessment.Interview.BehaviorQuestions...)
		}
		if questions == nil {
			questions = []agentmodel.Question{}
		}

		rankings = append(rankings, agentmodel.Ranking{
			Rank:  rank,
			Name:  c.Name,
			Scores: agentmodel.ScoreBreakdown{
				ResumeMatch:     resumeMatch,
				DimensionScores: dimensionScores,
				TechDepth:       techDepth,
				Overall:         score,
			},
			Tier:            tier,
			Rationale:       rationale,
			Strengths:       strengths,
			Risks:           risks,
			InterviewFocus:  focus,
			CustomQuestions: questions,
		})
	}

	// 未决策时按 score 降序排
	if decisionPending {
		sort.Slice(rankings, func(i, j int) bool {
			return rankings[i].Scores.Overall > rankings[j].Scores.Overall
		})
		for i := range rankings {
			rankings[i].Rank = i + 1
		}
	}

	// 收集梯队
	firstTier, secondTier, thirdTier := []string{}, []string{}, []string{}
	summary := ""
	if !decisionPending {
		for _, r := range rankings {
			switch r.Tier {
			case "first":
				firstTier = append(firstTier, r.Name)
			case "second":
				secondTier = append(secondTier, r.Name)
			default:
				thirdTier = append(thirdTier, r.Name)
			}
		}
		summary = "建议优先面试第一梯队候选人"
		if len(firstTier) > 0 {
			names := ""
			for i, n := range firstTier {
				if i > 0 { names += "、" }
				names += n
			}
			summary += "：" + names
		}
	}

	report := agentmodel.Report{
		JobTitle:        job.Title,
		JobType:         agentmodel.JobType(job.Type),
		DecisionPending: decisionPending,
		Rankings:        rankings,
		Recommendation: agentmodel.Recommendation{
			FirstTier:  firstTier,
			SecondTier: secondTier,
			ThirdTier:  thirdTier,
			Summary:    summary,
		},
	}

	writeJSON(w, http.StatusOK, report)
}

func safeSlice[T any](ptr *T, getter func(*T) []string) []string {
	if ptr == nil { return []string{} }
	s := getter(ptr)
	if s == nil { return []string{} }
	return s
}
```

- [ ] **Step 3: Register `/decide` route in `router.go`**

Add after the report route:

```go
	mux.HandleFunc("POST /api/v1/jobs/{jobID}/decide", h.Decide)
```

- [ ] **Step 4: Verify compilation**

```bash
cd D:\golangProject\muilAgent && go build ./backend/...
```

Fix any errors.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/api/handler_decision.go backend/internal/api/handler_report.go backend/internal/api/router.go
git commit -m "feat: add POST /decide endpoint, update GET /report for decision_pending mode"
```

---

### Task 11: Frontend — 类型定义 + API

**Files:**
- Modify: `frontend/src/types/index.ts`
- Modify: `frontend/src/api/jobs.ts`

**Interfaces:**
- Produces: `DimensionScore`, `ScoringDimension`, `DecisionResult` types; `triggerDecision()` API function; updated `ResumeResult`, `Candidate`, `ScoreBreakdown`, `Ranking`, `Report`

- [ ] **Step 1: Update `frontend/src/types/index.ts`**

Make these changes:
1. Add `DimensionScore`, `ScoringDimension`, `DecisionResult` interfaces
2. Change `ResumeResult.match_score` to `number` and add `dimension_scores`
3. Add `decision?` to `Candidate`
4. Add `dimension_scores` to `ScoreBreakdown`, change `resume_match` to `number`
5. Add `rationale` to `Ranking`
6. Add `decision_pending` to `Report`

```typescript
// 新增 interfaces
export interface DimensionScore {
  id: string
  name: string
  score: number
}

export interface ScoringDimension {
  id: string
  name: string
  weight: number
  description: string
  rubric: string
}

export interface DecisionResult {
  rank: number
  final_tier: string
  rationale: string
  overall_score: number
  decided_at: string
}

// ResumeResult — match_score 改为 number，新增 dimension_scores
export interface ResumeResult {
  skills: string[]
  experience: ExperienceItem[]
  education: string
  dimension_scores: DimensionScore[]
  match_score: number
  highlights: string[]
  concerns: string[]
  vague_points: string[]
}

// Candidate — 新增 decision?
export interface Candidate {
  id: string
  job_id: string
  name: string
  file_name: string
  status: CandidateStatus
  uploaded_at: string
  overall_score: number
  tier: Tier
  assessment: CandidateAssessment
  decision?: DecisionResult
}

// ScoreBreakdown — resume_match 改为 number，新增 dimension_scores
export interface ScoreBreakdown {
  resume_match: number
  dimension_scores: DimensionScore[]
  tech_depth?: string
  overall: number
}

// Ranking — 新增 rationale
export interface Ranking {
  rank: number
  name: string
  scores: ScoreBreakdown
  tier: Tier
  rationale: string
  strengths: string[]
  risks: string[]
  interview_focus: string[]
  custom_questions: Question[]
}

// Report — 新增 decision_pending
export interface Report {
  job_title: string
  job_type: JobType
  decision_pending: boolean
  rankings: Ranking[]
  recommendation: Recommendation
}
```

- [ ] **Step 2: Add `triggerDecision` to `frontend/src/api/jobs.ts`**

```typescript
export function triggerDecision(jobId: string) {
  return http.post<Report>(`/jobs/${jobId}/decide`).then((res) => res.data)
}
```

- [ ] **Step 3: Commit**

```bash
git add frontend/src/types/index.ts frontend/src/api/jobs.ts
git commit -m "feat: add frontend types and API for dimension scoring and decision"
```

---

### Task 12: Frontend — CandidateDetailDrawer 维度分展示

**Files:**
- Modify: `frontend/src/components/CandidateDetailDrawer.vue`

- [ ] **Step 1: Replace the resume match score section with dimension breakdown**

In the template, replace the single progress bar for match_score with a dimension-by-dimension list. Change:

```html
<div class="field-block">
  <div class="field-label">岗位匹配度</div>
  <el-progress
    :percentage="candidate.assessment.resume.match_score"
    :color="progressColor(candidate.assessment.resume.match_score)"
  />
</div>
```

To:

```html
<div class="field-block" v-if="candidate.assessment.resume.dimension_scores?.length">
  <div class="field-label">维度评分</div>
  <div class="dimension-row" v-for="ds in candidate.assessment.resume.dimension_scores" :key="ds.id">
    <span class="dim-name">{{ ds.name }}</span>
    <el-progress
      :percentage="ds.score"
      :color="progressColor(ds.score)"
      :stroke-width="6"
      style="flex: 1; margin: 0 8px"
    />
    <span class="dim-score">{{ ds.score }}</span>
  </div>
  <div class="weighted-total">
    <span class="field-label">加权总分</span>
    <span class="weighted-score">{{ candidate.assessment.resume.match_score }}</span>
  </div>
</div>
<div class="field-block" v-else>
  <div class="field-label">岗位匹配度</div>
  <el-progress
    :percentage="candidate.assessment.resume.match_score"
    :color="progressColor(candidate.assessment.resume.match_score)"
  />
</div>
```

Add scoped styles:

```css
.dimension-row {
  display: flex;
  align-items: center;
  margin-bottom: 8px;
  font-size: 13px;
}
.dim-name {
  width: 120px;
  color: #606266;
  flex-shrink: 0;
}
.dim-score {
  width: 32px;
  text-align: right;
  font-weight: 600;
  color: #303133;
  flex-shrink: 0;
}
.weighted-total {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px solid #ebeef5;
}
.weighted-score {
  font-size: 16px;
  font-weight: 700;
  color: #303133;
}
```

Also update `tierLabel` to handle `"pending"`:

```typescript
function tierLabel(tier: string) {
  return { first: '第一梯队', second: '第二梯队', third: '第三梯队', pending: '待决策' }[tier] ?? tier
}

function tierTagType(tier: string): 'success' | 'warning' | 'info' {
  return (
    ({ first: 'success', second: 'warning', third: 'info', pending: 'info' } as Record<string, 'success' | 'warning' | 'info'>)[
      tier
    ] ?? 'info'
  )
}
```

- [ ] **Step 2: Commit**

```bash
git add frontend/src/components/CandidateDetailDrawer.vue
git commit -m "feat: show dimension score breakdown in candidate detail drawer"
```

---

### Task 13: Frontend — JobDetail 决策按钮 + 状态条 + Report 适配

**Files:**
- Modify: `frontend/src/views/JobDetail.vue`

- [ ] **Step 1: Add decision state and button**

Add to `<script setup>`:

```typescript
import { ElMessageBox } from 'element-plus'

const deciding = ref(false)

async function handleDecide() {
  try {
    await ElMessageBox.confirm(
      '将对所有已完成候选人进行综合评估，确定最终梯队和排名',
      '确认决策',
      { confirmButtonText: '开始决策', cancelButtonText: '取消', type: 'info' }
    )
  } catch {
    return
  }
  deciding.value = true
  try {
    await jobsApi.triggerDecision(jobId)
    ElMessage.success('决策完成')
    await loadCandidates()
    if (activeTab.value === 'report') {
      await loadReport()
    }
  } catch (e: any) {
    ElMessage.error(e.response?.data?.error || '决策失败，请重试')
  } finally {
    deciding.value = false
  }
}
```

- [ ] **Step 2: Add status bar + decision button in template**

Add above the `<el-tabs>` in the template:

```html
<div class="status-bar" v-if="job">
  <el-alert
    v-if="!job.scoring_ready"
    title="正在分析岗位要求，分析完成后可上传候选人简历..."
    type="warning"
    show-icon
    :closable="false"
  />
  <el-alert
    v-else-if="candidates.length === 0"
    title="岗位分析完成，请上传候选人简历"
    type="info"
    show-icon
    :closable="false"
  />
  <el-alert
    v-else-if="candidates.some(c => c.status === 'pending' || c.status === 'analyzing')"
    :title="`${candidates.filter(c => c.status === 'completed').length}/${candidates.length} 个候选人评估完成`"
    type="warning"
    show-icon
    :closable="false"
  />
  <el-alert
    v-else-if="!candidates.some(c => c.decision?.final_tier)"
    title="所有候选人评估完成，点击「开始决策」生成最终排名"
    type="success"
    show-icon
    :closable="false"
  >
    <template #default>
      <el-button type="primary" size="small" :loading="deciding" @click="handleDecide">开始决策</el-button>
    </template>
  </el-alert>
  <el-alert
    v-else
    :title="`决策完成 · ${(candidates.find(c => c.decision?.decided_at)?.decision?.decided_at || '').slice(0, 10)}`"
    type="success"
    show-icon
    :closable="false"
  >
    <template #default>
      <el-button size="small" :loading="deciding" @click="handleDecide">重新决策</el-button>
    </template>
  </el-alert>
</div>
```

- [ ] **Step 3: Update tier column in candidates table to handle "pending"**

Add `pending` to `tierLabel` and `tierTagType` for the candidates table — the existing functions need to be updated:

```typescript
function tierLabel(tier: string) {
  return (
    { first: '第一梯队', second: '第二梯队', third: '第三梯队', pending: '待决策' } as Record<string, string>
  )[tier] ?? tier || '待决策'
}
```

- [ ] **Step 4: Update report tab for decision_pending mode**

In the report tab template:
- Show a banner when `report.decision_pending` is true: `「当前为加权分临时排名，点击「开始决策」生成 AI 综合评估」`
- Show rationale column in rankings table
- Show empty tier cards when `decision_pending` is true

Add inside the report tab, after the `<el-alert>` for summary:

```html
<el-alert
  v-if="report.decision_pending"
  title="当前为加权分临时排名，点击上方按钮生成 AI 综合评估"
  type="info"
  show-icon
  :closable="false"
  class="report-summary"
/>
```

In the rankings table, add a rationale column before the interview focus:

```html
<el-table-column label="决策理由" min-width="180" show-overflow-tooltip>
  <template #default="{ row }">{{ row.rationale || '—' }}</template>
</el-table-column>
```

- [ ] **Step 5: Add scoring_ready to the Job type**

Update `frontend/src/types/index.ts`:

```typescript
export interface Job {
  id: string
  title: string
  type: JobType
  description: string
  requirements?: string
  responsibilities?: string
  scoring_ready: boolean
  scoring_config?: { dimensions: ScoringDimension[]; analyzed_at: string }
  created_at: string
  candidate_count: number
}
```

- [ ] **Step 6: Verify frontend builds**

```bash
cd D:\golangProject\muilAgent\frontend && npm run build
```

Fix any TypeScript errors.

- [ ] **Step 7: Commit**

```bash
git add frontend/src/views/JobDetail.vue frontend/src/types/index.ts
git commit -m "feat: add decision button, status bar, and report adaptation in JobDetail"
```

---

### Task 14: End-to-end smoke test

- [ ] **Step 1: Start the backend**

```bash
cd D:\golangProject\muilAgent && go run ./backend/
```

- [ ] **Step 2: Create a job via API**

```bash
curl -X POST http://localhost:8080/api/v1/auth/register -H "Content-Type: application/json" -d "{\"username\":\"test\",\"password\":\"test123\",\"name\":\"Test\"}"
# Use the token from response
curl -X POST http://localhost:8080/api/v1/jobs -H "Content-Type: application/json" -H "Authorization: Bearer <token>" -d "{\"title\":\"高级推荐算法工程师\",\"type\":\"tech\",\"description\":\"负责推荐系统架构设计与优化...\"}"
```

- [ ] **Step 3: Wait for JD analysis, verify scoring_config populated**

Poll `GET /api/v1/jobs` until `scoring_ready: true`.

- [ ] **Step 4: Upload a candidate, verify dimension scores in assessment**

```bash
curl -X POST http://localhost:8080/api/v1/jobs/1/candidates -H "Content-Type: application/json" -H "Authorization: Bearer <token>" -d "{\"name\":\"张三\",\"resume_text\":\"5年推荐系统经验，精通Spark和Python...\"}"
```

Wait for status=completed, check `GET /api/v1/jobs/1/candidates` → assessment has `dimension_scores` and weighted `match_score`.

- [ ] **Step 5: Run decision**

```bash
curl -X POST http://localhost:8080/api/v1/jobs/1/decide -H "Authorization: Bearer <token>"
```

Verify: tier populated, decision JSON with rationale, report returns `decision_pending: false`.

- [ ] **Step 6: Commit (if all passes)**

No commit — this is verification only.

---

## Self-Review

**Spec coverage:** Each spec section maps to a task:
- §3.1 JobModel → Task 2
- §3.2 CandidateModel → Task 2
- §3.3 Internal models → Task 1
- §3.4 Report → Task 1
- §4 JD Analysis → Task 4
- §5 Resume revamp → Task 5
- §6.1-6.9 Decision API → Tasks 7, 8, 10
- §7 Frontend → Tasks 11, 12, 13
- §8 Error handling → Embedded in each handler
- §9 Migration → Task 2 auto-migrate

**Placeholder scan:** No TBD, TODO, or vague "implement later" — all steps have concrete code.

**Type consistency:** `DimensionScore`, `ScoringDimension`, `DecisionResult` defined in Task 1 and used consistently through Tasks 5, 7, 8, 10, 11, 12, 13.
