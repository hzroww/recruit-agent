# Decision Agent 接入与维度化评分 — 设计文档

**日期：** 2026-07-07
**状态：** 待实现

---

## 1. 目标

解决当前三个问题：

1. **评分不稳定** — Resume Agent 的 `match_score` 是 LLM 黑盒输出的单一数值，同一份简历两次上传可能得到不同分数。
2. **Decision Agent 未接入** — 代码中存在但异步路径 `EvaluateSingle()` 从未调用，形同虚设。
3. **Interview / Tech Review 不参与决策** — 技术深度、一致性分析等定性结果只展示，不影响梯队划分。

改造为 **维度化评分 + 用户触发 Decision Agent** 的流水线架构。

---

## 2. 架构

### 2.1 整体流程

```
岗位创建
    │
    ▼
JD Analysis Agent（异步）──→ 输出维度 + 权重 ──→ 存入 job.scoring_config
    │
    ▼
候选人上传 ──→ 等待 scoring_config 就绪
    │
    ▼
Resume Agent（按维度打分）──→ 代码算加权分 ──→ 存入 candidate.overall_score
    │
    ├──→ Interview Agent（并行）──→ 面试题 + 评分维度
    │
    └──→ Tech Review Agent（并行）──→ 技术深度 + 一致性
    │
    ▼
用户点击「开始决策」
    │
    ▼
Decision Agent（批量，所有已完成候选人）
    │
    ▼
输出 tier + rank + rationale ──→ 回写 candidate 表
    │
    ▼
前端展示最终排名 & Report
```

### 2.2 四个关键原则

1. **LLM 定维度、代码算分数** — 维度和权重由 LLM 根据 JD 自由生成，加权计算由代码执行，消除 LLM 非确定性对数值的影响。
2. **ID 对齐、name 展示** — 维度用 snake_case `id` 做匹配 key，`name` 仅用于 UI 展示。即使 LLM 在简历打分时把维度名写成近义词或变体，只要 `id` 正确就能对齐。
3. **决策由人触发** — Decision Agent 不自动运行，用户上传完所有候选人后手动点击按钮。
4. **原始数据不可变** — Decision Agent 只写 `decision` 字段和 `tier`/`overall_score`，不修改 `assessment` 原始结果。

---

## 3. 数据模型

### 3.1 JobModel（backend/internal/model/job.go）

新增字段：

```go
ScoringConfig datatypes.JSON `gorm:"type:json" json:"scoring_config"`
ScoringReady  bool           `gorm:"default:false" json:"scoring_ready"`
```

`scoring_config` JSON 结构：

```json
{
  "dimensions": [
    {
      "id": "recommendation_experience",
      "name": "推荐系统实战经验",
      "weight": 0.30,
      "description": "候选人在推荐系统领域的实际项目经验深度",
      "rubric": "无相关经验:0-20, 基础了解:21-40, 独立负责过模块:41-60, 主导过完整系统:61-80, 行业标杆级:81-100"
    },
    {
      "id": "data_scale_ability",
      "name": "大规模数据处理能力",
      "weight": 0.25,
      "description": "处理 TB/PB 级数据的工程能力",
      "rubric": "..."
    },
    {
      "id": "engineering_delivery",
      "name": "工程落地能力",
      "weight": 0.20,
      "description": "...",
      "rubric": "..."
    }
  ],
  "analyzed_at": "2026-07-07T10:00:00Z"
}
```

- `id`：**稳定标识符**，snake_case，LLM 生成后不再变化。Resume Agent 用 `id` 对齐维度，不靠 `name` 字符串匹配
- `name`：展示用中文名，LLM 自由命名
- `description`：该维度的具体含义说明，指导 Resume Agent 理解打分范围
- `rubric`：打分锚点（0-100），减少 LLM 评分的主观漂移
- `dimensions`：3~8 个，完全由 LLM 根据 JD 自由生成
- `weight`：LLM 自由分配，代码在计算时归一化
- `ScoringReady`：JD 分析完成后置为 true，候选人上传时检查此标记

### 3.2 CandidateModel（backend/internal/model/candidate.go）

现有字段不变：

```go
OverallScore *int           `json:"overall_score"`
Tier         string         `gorm:"size:16" json:"tier"`
Assessment   datatypes.JSON `gorm:"type:json" json:"assessment"`
```

新增字段：

```go
Decision datatypes.JSON `gorm:"type:json" json:"decision"`
```

`decision` JSON 结构：

```json
{
  "rank": 1,
  "final_tier": "first",
  "rationale": "推荐系统经验深厚，代码质量高，技术栈与岗位要求高度一致",
  "overall_score": 92,
  "decided_at": "2026-07-07T12:00:00Z"
}
```

### 3.3 内部 model 变更（internal/model/assessment.go）

#### 新增：JobScoringConfig

```go
type JobScoringConfig struct {
    Dimensions []ScoringDimension `json:"dimensions"`
    AnalyzedAt string             `json:"analyzed_at"`
}

type ScoringDimension struct {
    ID          string  `json:"id"`          // snake_case 稳定标识符，如 "recommendation_experience"
    Name        string  `json:"name"`        // 展示用中文名
    Weight      float64 `json:"weight"`
    Description string  `json:"description"` // 维度说明，指导 LLM 打分
    Rubric      string  `json:"rubric"`      // 打分锚点，如 "无相关经验:0-20, 基础:21-40, ..."
}
```

#### 新增：DimensionScore

```go
type DimensionScore struct {
    ID    string `json:"id"`    // 对应 ScoringDimension.ID，用于对齐
    Name  string `json:"name"`  // LLM 可复述维度名，仅展示用
    Score int    `json:"score"` // 0-100
}
```

**对齐规则**：加权计算时用 `DimensionScore.ID` 匹配 `ScoringDimension.ID`，不依赖 `name` 字符串。即使 LLM 把维度名写成近义词或变体，只要 `id` 正确就能匹配。

#### ResumeResult 变更

```diff
type ResumeResult struct {
    Skills          []string          `json:"skills"`
    Experience      []ExperienceItem  `json:"experience"`
    Education       string            `json:"education"`
-   MatchScore      int               `json:"match_score"`
+   DimensionScores []DimensionScore  `json:"dimension_scores"`
+   MatchScore      float64           `json:"match_score"` // 代码计算的加权分
    Highlights      []string          `json:"highlights"`
    Concerns        []string          `json:"concerns"`
    VaguePoints     []string          `json:"vague_points"`
}
```

#### 新增：DecisionResult

```go
type DecisionResult struct {
    Rank        int    `json:"rank"`
    FinalTier   string `json:"final_tier"`
    Rationale   string `json:"rationale"`
    OverallScore int   `json:"overall_score"`
    DecidedAt   string `json:"decided_at"`
}
```

#### CandidateAssessment 变更

```diff
type CandidateAssessment struct {
    CandidateName string             `json:"candidate_name"`
    Resume        *ResumeResult      `json:"resume,omitempty"`
    Interview     *InterviewResult   `json:"interview,omitempty"`
    TechReview    *TechReviewResult  `json:"tech_review,omitempty"`
+   Decision      *DecisionResult    `json:"decision,omitempty"`
    Errors        []string           `json:"errors,omitempty"`
}
```

### 3.4 Report 相关（internal/model/report.go）

Report 新增 `DecisionPending` 字段：

```diff
type Report struct {
    JobTitle        string         `json:"job_title"`
    JobType         JobType        `json:"job_type"`
+   DecisionPending bool           `json:"decision_pending"`
    Rankings        []Ranking      `json:"rankings"`
    Recommendation  Recommendation `json:"recommendation"`
}
```

Ranking 新增 `Rationale` 字段：

```diff
type Ranking struct {
    Rank            int            `json:"rank"`
    Name            string         `json:"name"`
    Scores          ScoreBreakdown `json:"scores"`
    Tier            string         `json:"tier"`
+   Rationale       string         `json:"rationale"`
    Strengths       []string       `json:"strengths"`
    Risks           []string       `json:"risks"`
    InterviewFocus  []string       `json:"interview_focus"`
    CustomQuestions []Question     `json:"custom_questions"`
}
```

ScoreBreakdown 新增维度详情：

```diff
type ScoreBreakdown struct {
    ResumeMatch     float64          `json:"resume_match"`
+   DimensionScores []DimensionScore `json:"dimension_scores"`
    TechDepth       string           `json:"tech_depth,omitempty"`
    Overall         int              `json:"overall"`
}
```

---

## 4. JD Analysis Agent

### 4.1 概述

新增 Agent 类型，在岗位创建后异步分析 JD，生成评分维度和权重。

### 4.2 触发

`POST /api/v1/jobs` → 岗位创建成功 → 异步启动 `analyzeJD(db, jobID)`

### 4.3 输入

```
Job:
  title
  type (tech / non-tech)
  description
  requirements
  responsibilities
```

### 4.4 输出

```json
{
  "dimensions": [
    {
      "id": "recommendation_experience",
      "name": "推荐系统实战经验",
      "weight": 0.30,
      "description": "候选人在推荐系统领域的实际项目经验深度，包括召回、排序、特征工程等环节",
      "rubric": "无相关经验:0-20, 了解基本概念:21-40, 参与过推荐项目:41-60, 独立负责核心模块:61-80, 主导大型推荐系统:81-100"
    }
  ]
}
```

- `id`：snake_case，LLM 根据维度名生成，一旦生成不可变。例如"推荐系统实战经验" → `recommendation_experience`
- `name`：中文展示名，LLM 自由命名
- `weight`：LLM 根据岗位要求的重要性自由分配，代码在计算时归一化确保和为 1.0
- `description`：该维度衡量什么的详细说明，Resume Agent 据此判断如何给简历打分
- `rubric`：0-100 分的锚点描述，减少 LLM 评分的主观漂移，让同一份简历在不同轮次打分更稳定

### 4.5 落库

- `job.scoring_config` = 输出 JSON
- `job.scoring_ready` = true

### 4.6 错误处理

- 分析失败 → `job.scoring_ready` 保持 false
- 前端显示「岗位分析失败」，用户可删除岗位重新创建
- 可考虑增加重试机制（未来迭代）

### 4.7 Prompt 要点

- 强调维度应覆盖简历的方方面面（匹配度、经验、学历、项目、技术广度、竞赛/其他）
- 维度数量 3~8 个
- 每个维度的权重反映该岗位对此维度的重视程度

### 4.8 代码位置

- `internal/agent/jdanalyzer.go` — Agent 实现
- `internal/llm/prompts/jd_analysis_system.txt` — System prompt
- `backend/internal/api/evaluator.go` — `analyzeJD()` 函数

---

## 5. Resume Agent 改造

### 5.1 输入变更

原有输入基础上新增维度和权重：

```go
type AgentInput struct {
    JobDescription   string
    ResumeText       string
    StructuredResume *ResumeResult  // 不变
    PortfolioTexts   []string       // 不变
    // 新增
    Dimensions       []ScoringDimension  // 来自 job.scoring_config
}
```

### 5.2 输出变更

- 原有的 skills、experience、education、highlights、concerns、vague_points **保持不变**
- `match_score` 改为 `dimension_scores`：LLM 针对每个维度输出 `{id, name, score}`，其中 `id` 必须来自输入中的 `ScoringDimension.ID`，`name` 可复述或微调，仅用于前端展示
- 代码用 `id` 对齐权重后计算加权分，不依赖 `name` 字符串匹配

### 5.3 加权计算（代码实现）

用 `DimensionScore.ID` 匹配 `ScoringDimension.ID`，不依赖 `name`：

```go
func computeWeightedScore(scores []DimensionScore, dimensions []ScoringDimension) float64 {
    weightMap := make(map[string]float64)
    totalWeight := 0.0
    for _, d := range dimensions {
        totalWeight += d.Weight
    }
    // 归一化
    for _, d := range dimensions {
        weightMap[d.ID] = d.Weight / totalWeight
    }

    var total float64
    for _, s := range scores {
        if w, ok := weightMap[s.ID]; ok {
            total += float64(s.Score) * w
        }
    }
    return math.Round(total*10) / 10 // 保留一位小数
}
```

**防御**：如果 `DimensionScore.ID` 在 `weightMap` 中找不到，该维度不计入总分并记录 warning 日志，防止 LLM 捏造不存在的维度 ID。

### 5.4 候选人上传流程

`POST /api/v1/jobs/{jobID}/candidates` → 检查 `job.scoring_ready`：

- `false` → 返回 `409 Conflict` + `"job analysis not ready"`
- `true` → 创建候选人 records（status=pending）→ 启动 evaluateAsync

### 5.5 evaluateAsync 变更

```diff
- overallScore = assessment.Resume.MatchScore
- if overallScore >= 80 { tier = "first" }
+ overallScore = int(assessment.Resume.MatchScore) // 加权分
+ // 不在此处设定 tier，留给 Decision Agent
```

---

## 6. Decision Agent 接入

### 6.1 API 端点

```
POST /api/v1/jobs/{jobID}/decide
```

**认证**：需要 Bearer Token（现有中间件）

**响应**：`200 OK` + Report JSON（与 GET /report 格式一致，但数据来自 Decision Agent）

**前置条件**：
- 岗位存在且属于当前用户
- `job.scoring_ready == true`
- 至少 1 个 status=completed 的候选人
- 不满足 → `400 Bad Request` + 具体错误信息

### 6.2 Decision Agent 输入

将所有已完成候选人 + 岗位信息打包：

```
Job:
  title, type, description
  评分维度: [{name, weight}, ...]

Candidates (completed):
  1. 张三
     维度分: [
       {"id": "recommendation_experience", "name": "推荐系统实战经验", "score": 90},
       {"id": "data_scale_ability", "name": "大规模数据处理能力", "score": 75},
       ...
     ]
     加权总分: 83.5
     技术审核: {
       技术栈匹配: "候选人使用 Python/Spark...",
       代码质量: "代码结构清晰...",
       一致性: "简历声称的分布式经验与代码实现一致",
       深度评级: "深度"
     }
     面试策略: {
       评分维度: ["系统设计能力", "团队协作"],
       技术题: [...],
       行为题: [...]
     }
     亮点: [...]
     疑点: [...]
  2. 李四
     ...
```

### 6.3 Decision Agent 输出

```json
{
  "rankings": [
    {
      "name": "张三",
      "rank": 1,
      "tier": "first",
      "rationale": "推荐系统经验深厚、代码质量高、技术栈与岗位要求高度一致，建议立即安排面试",
      "overall_score": 92
    }
  ],
  "recommendation": {
    "first_tier": ["张三"],
    "second_tier": ["李四", "王五"],
    "third_tier": [],
    "summary": "建议优先面试张三，李四和王五可作为备选..."
  }
}
```

### 6.4 落库

对每个候选人：

```sql
UPDATE candidates SET
  tier = '<tier>',
  overall_score = <overall_score>,
  decision = '<DecisionResult JSON>'
WHERE id = <candidate_id>
```

同时更新 `CandidateAssessment.Decision` 字段（在 assessment JSON 中新增 decision 节点）。

### 6.5 幂等

多次点击「重新决策」→ Decision Agent 重新运行 → 覆盖上次 `decision` / `tier` / `overall_score`。

### 6.6 降级

- Decision Agent 调用失败 → 返回 `500` + `"decision failed, please retry"`
- 已入库的 assessment / decision 不受影响
- 超时时间：3 分钟

### 6.7 GET /report 变更

`GET /api/v1/jobs/{jobID}/report` **始终返回 rankings**，行为按是否已决策区分：

**未决策时**：
- 从 candidate 表读取所有 completed 候选人
- 按 `overall_score`（加权分）降序排列
- `tier` = `"pending"`，`rationale` = `""`
- 响应额外带 `"decision_pending": true`
- 前端可展示「客观分排行榜」，梯队处显示「待决策」

**已决策时**：
- 从 candidate 表的 `decision` JSON 读取 rank、final_tier、rationale
- 用 Decision Agent 的值覆盖 ranking 对应字段
- `"decision_pending": false`
- 前端展示完整排名 + 梯队 + 决策理由

```json
// 未决策时的 Report 响应
{
  "job_title": "高级推荐算法工程师",
  "job_type": "tech",
  "decision_pending": true,
  "rankings": [
    {
      "rank": 1,
      "name": "张三",
      "scores": { "resume_match": 83.5, "dimension_scores": [...], "overall": 83 },
      "tier": "pending",
      "rationale": "",
      "strengths": ["..."],
      "risks": ["..."],
      ...
    }
  ],
  "recommendation": { "first_tier": [], "second_tier": [], "third_tier": [], "summary": "" }
}
```

这样用户不点按钮也能看到客观分排行，点按钮后获得 AI 综合梯队和理由。

### 6.8 Orchestrator 变更

`EvaluateSingle()` 保持不变（仍然只调 3 个 Agent）。

新增 `MakeDecision(ctx, job, assessments []*CandidateAssessment) (*Report, error)` 方法，封装 Decision Agent 调用。

### 6.9 代码位置

- `internal/orchestrator/orchestrator.go` — 新增 `MakeDecision()` 方法
- `backend/internal/api/handler_decision.go` — 新增 handler
- `backend/internal/api/router.go` — 注册 `/decide` 路由

---

## 7. 前端变更

### 7.1 新增 API 函数（frontend/src/api/jobs.ts）

```typescript
export function triggerDecision(jobId: string): Promise<Report> {
  return http.post(`/jobs/${jobId}/decide`)
}
```

### 7.2 类型定义变更（frontend/src/types/index.ts）

```diff
interface ResumeResult {
- match_score: number
+ dimension_scores: DimensionScore[]
+ match_score: number  // float, weighted total
  ...
}

+ interface DimensionScore {
+   id: string     // snake_case, 对应 ScoringDimension.id
+   name: string   // 展示名
+   score: number  // 0-100
+ }

+ interface ScoringDimension {
+   id: string
+   name: string
+   weight: number
+   description: string
+   rubric: string
+ }

interface Candidate {
  ...
+ decision?: DecisionResult
}

+ interface DecisionResult {
+   rank: number
+   final_tier: string
+   rationale: string
+   overall_score: number
+   decided_at: string
+ }

interface ScoreBreakdown {
  resume_match: number
+ dimension_scores: DimensionScore[]
  tech_depth?: string
  overall: number
}

interface Ranking {
  ...
+ rationale: string
}
```

### 7.3 岗位详情页 — 状态提示

候选人列表上方增加状态条：

| scoring_ready | 候选人 | decision | 提示 |
|---|---|---|---|
| false | — | — | 「正在分析岗位要求…」+ 移除上传按钮 |
| true | 0 | — | 「请上传候选人简历」 |
| true | 评估中 | — | 「N/M 个候选人评估完成」 |
| true | 全部完成 | 未决策 | ✅「点击「开始决策」生成最终排名」+ 决策按钮 |
| true | — | 已决策 | 「决策完成 · 2026-07-07 12:00」+ 「重新决策」按钮 |

### 7.4 候选人列表 — 决策前

- Tier 列：显示「待决策」（灰色 tag）
- Overall Score 列：显示加权总分

### 7.5 候选人详情抽屉 — 维度分展示

简历评估区域改为：

```
简历评估
┌──────────────────────────────────────────┐
│ 维度                 得分     权重        │
│ 推荐系统实战经验       90     30%  ████▓  │
│ 大规模数据处理能力     75     25%  ███▓   │
│ 工程落地能力           85     20%  ████   │
│ 技术栈广度             70     15%  ███    │
│ 竞赛/开源贡献          60     10%  ██▓    │
├──────────────────────────────────────────┤
│ 加权总分  78.5                           │
│ ████████████░░░░░░  78.5                 │
└──────────────────────────────────────────┘
```

剩余区域（技能、教育、经历、亮点、疑点、面试策略、技术审核）布局不变。

### 7.6 «开始决策» 按钮

- 位于候选人列表工具栏区域 + Report 页签顶部
- 点击后弹出确认：「将对所有已完成候选人进行综合评估，确定最终梯队和排名」
- 调用 `POST /api/v1/jobs/{jobID}/decide`
- Loading 状态，完成后刷新页面

### 7.7 Report 页签

- **始终显示排名表**：未决策时按加权分排序，tier 列显示「待决策」；已决策时显示 Decision Agent 的 rank/tier/rationale
- 排名表新增「决策理由」列（rationale 文本，未决策时为空）
- 梯队卡片：未决策时全部为空，已决策后显示 Decision Agent 的分组
- 未决策时顶部提示：「当前为加权分临时排名，点击「开始决策」生成 AI 综合评估」

### 7.8 状态轮询

现有 `setInterval` 轮询 `/candidates` 列表已覆盖。增加对 `scoring_ready` 和 `decision` 状态的判断逻辑。

---

## 8. 错误处理

| 场景 | 行为 |
|---|---|
| JD 分析失败 | `scoring_ready` 不变，前端显示错误，用户可删除岗位重试 |
| 候选人上传时 scoring 未就绪 | 409 + 提示文字 |
| Resume Agent 失败 | assessment.errors 记录，status=failed |
| 全部候选人评估失败 | Decision 按钮仍显示但点击时返回错误 |
| Decision Agent 超时 | 500 + 提示重试，已有数据不丢失 |
| 重复点击决策 | 幂等覆盖 |
| Decision Agent 被取消（ctx） | 回滚，保留上次 decision |

---

## 9. 数据迁移

- `jobs` 表新增 `scoring_config`（JSON）和 `scoring_ready`（bool）列
- `candidates` 表新增 `decision`（JSON）列
- 旧数据兼容：
  - 旧岗位 → `scoring_ready = false`，可通过新增 API `POST /api/v1/jobs/{jobID}/analyze` 手动触发 JD 分析
  - 旧候选人 → `decision` 为 NULL，`tier` 保留旧值，决策后覆盖
- 无需历史数据回填

---

## 10. 待实现文件清单

### 新增文件

| 文件 | 说明 |
|---|---|
| `internal/agent/jdanalyzer.go` | JD Analysis Agent |
| `internal/llm/prompts/jd_analysis_system.txt` | JD Analysis system prompt |
| `backend/internal/api/handler_decision.go` | POST /decide handler |

### 修改文件

| 文件 | 变更内容 |
|---|---|
| `internal/model/assessment.go` | 新增 DimensionScore、JobScoringConfig、ScoringDimension；ResumeResult 改为 dimension_scores；新增 DecisionResult |
| `internal/model/report.go` | Ranking 新增 rationale；ScoreBreakdown 新增 dimension_scores |
| `internal/agent/agent.go` | AgentInput 新增 Dimensions 字段 |
| `internal/agent/resume.go` | 按维度打分，输出 dimension_scores |
| `internal/agent/decision.go` | 适配新的输入格式（维度分 + tech review + interview） |
| `internal/orchestrator/orchestrator.go` | 新增 MakeDecision() 方法 |
| `internal/llm/prompts/resume_system.txt` | 改为维度化评分指令 |
| `internal/llm/prompts/decision_system.txt` | 适配新输入格式 |
| `backend/internal/model/job.go` | 新增 ScoringConfig、ScoringReady |
| `backend/internal/model/candidate.go` | 新增 Decision |
| `backend/internal/api/evaluator.go` | 新增 analyzeJD()；evaluateAsync 改为等待 scoring_ready、计算加权分、不设 tier |
| `backend/internal/api/handler_jobs.go` | 岗位创建后触发 JD 分析 |
| `backend/internal/api/handler_candidates.go` | 候选人创建时检查 scoring_ready |
| `backend/internal/api/handler_report.go` | 改为读库返回 Decision 结果 |
| `backend/internal/api/router.go` | 注册 /decide 路由 |
| `backend/main.go` | 注册 JD Analysis Agent |
| `frontend/src/types/index.ts` | 类型定义更新 |
| `frontend/src/api/jobs.ts` | 新增 triggerDecision |
| `frontend/src/views/JobDetail.vue` | 状态提示条 + 决策按钮 + 维度分展示 |
| `frontend/src/components/CandidateDetailDrawer.vue` | 维度分逐项展示 |

---

## 11. 决策记录

| # | 决定 | 背景 |
|---|---|---|
| 1 | 维度名称由 LLM 根据 JD 自由生成，不做硬编码 | 不同岗位侧重不同语义 |
| 2 | 权重由 LLM 自由分配，代码归一化 | 降低 prompt 约束复杂度 |
| 3 | 候选人必须等待 JD 分析完成才能上传 | 避免没有维度时评估 |
| 4 | Decision Agent 由用户手动按钮触发 | 用户控制决策时机 |
| 5 | 加权计算在代码中执行，不交给 LLM | 避免 LLM 算术错误导致分数不稳定 |
| 6 | 维度用 stable `id`（snake_case）对齐，`name` 仅展示 | 防止 LLM 近义词/空格/标点导致 name 匹配失败 |
| 7 | 每个维度附带 `description` + `rubric` | 减少 LLM 主观评分漂移，让同一份简历多次打分更稳定 |
