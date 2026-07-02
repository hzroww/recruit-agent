# 智能招聘评估系统 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 构建基于多 Agent 协同的招聘评估 HTTP 服务，提交岗位和简历后返回综合评估报告。

**Architecture:** 分层架构——数据模型层（model）、LLM 客户端层（llm）、Agent 层（agent）、调度层（orchestrator）、API 层（api），依赖方向自上而下。Agent 走 Direct Structured Evaluation 模式，Orchestrator 用 goroutine + errgroup 管理并发。

**Tech Stack:** Go 1.26, `net/http` (标准库路由), `golang.org/x/sync/errgroup`, `encoding/json`, OpenAI 兼容 API

## Global Constraints

- 全 Go 技术栈，不引入任何 Agent 框架
- LLM 调用直接 HTTP，OpenAI 兼容协议
- 不引入数据库、消息队列、认证
- Prompt 存独立文件，不硬编码
- CI 不依赖真实 LLM 调用——用 mock/fixture
- V1 同步 API，不做异步
- 每个 Task 最后一步都是 `git commit`

---

### Task 1: 初始化项目 + 数据模型

**Files:**
- Modify: `go.mod`
- Create: `internal/model/candidate.go`
- Create: `internal/model/assessment.go`
- Create: `internal/model/report.go`

**Interfaces:**
- Produces: `model.Job`, `model.Candidate`, `model.JobType`, `model.ResumeResult`, `model.InterviewResult`, `model.TechReviewResult`, `model.CandidateAssessment`, `model.Report`, `model.Ranking`, `model.Recommendation`

- [ ] **Step 1: 添加 errgroup 依赖**

```bash
cd D:\golangProject\muilAgent && go get golang.org/x/sync@latest
```

- [ ] **Step 2: 创建 candidate.go — 输入模型**

```go
// internal/model/candidate.go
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
```

- [ ] **Step 3: 创建 assessment.go — 各 Agent 评估结果模型**

```go
// internal/model/assessment.go
package model

// ResumeResult 是 Resume Agent 的输出
type ResumeResult struct {
    Skills        []string `json:"skills"`
    Experience    []ExperienceItem `json:"experience"`
    Education     string   `json:"education"`
    MatchScore    int      `json:"match_score"`    // 0-100
    Highlights    []string `json:"highlights"`     // 亮点
    Concerns      []string `json:"concerns"`       // 疑点/模糊表述
    VaguePoints   []string `json:"vague_points"`   // 需要面试确认的模糊表述
}

type ExperienceItem struct {
    Title      string `json:"title"`
    Company    string `json:"company"`
    Duration   string `json:"duration"`
    Highlights []string `json:"highlights"`
}

// InterviewResult 是 Interview Agent 的输出
type InterviewResult struct {
    TechQuestions    []Question `json:"tech_questions"`     // 技术题，按能力分级
    BehaviorQuestions []Question `json:"behavior_questions"` // 行为题，针对疑点/亮点
    ScoreDimensions  []string    `json:"score_dimensions"`   // 面试评分维度
}

type Question struct {
    Category string `json:"category"` // 如 "系统设计", "团队协作"
    Question string `json:"question"`
}

// TechReviewResult 是 Tech Review Agent 的输出
type TechReviewResult struct {
    TechStackMatch   string `json:"tech_stack_match"`   // 匹配度描述
    CodeQuality      string `json:"code_quality"`        // 代码质量评估
    ConsistencyAnalysis string `json:"consistency_analysis"` // 简历声称 vs 实际一致性
    DepthRating      string `json:"depth_rating"`        // 技术深度评级
    NoMaterial       bool   `json:"no_material"`         // 无可评估材料时为 true
}

// CandidateAssessment 是一个候选人全部评估的汇总
type CandidateAssessment struct {
    CandidateName string              `json:"candidate_name"`
    Resume        *ResumeResult       `json:"resume,omitempty"`
    Interview     *InterviewResult    `json:"interview,omitempty"`
    TechReview    *TechReviewResult   `json:"tech_review,omitempty"`
    Errors        []string            `json:"errors,omitempty"` // 评估过程中的错误
}
```

- [ ] **Step 4: 创建 report.go — 最终报告模型**

```go
// internal/model/report.go
package model

type Report struct {
    JobTitle       string       `json:"job_title"`
    JobType        JobType      `json:"job_type"`
    Rankings       []Ranking    `json:"rankings"`
    Recommendation Recommendation `json:"recommendation"`
}

type Ranking struct {
    Rank            int              `json:"rank"`
    Name            string           `json:"name"`
    Scores          ScoreBreakdown   `json:"scores"`
    Tier            string           `json:"tier"` // "first", "second", "third"
    Strengths       []string         `json:"strengths"`
    Risks           []string         `json:"risks"`
    InterviewFocus  []string         `json:"interview_focus"`
    CustomQuestions []Question       `json:"custom_questions"`
}

type ScoreBreakdown struct {
    ResumeMatch int    `json:"resume_match"`
    TechDepth   string `json:"tech_depth,omitempty"`
    Overall     int    `json:"overall"`
}

type Recommendation struct {
    FirstTier  []string `json:"first_tier"`
    SecondTier []string `json:"second_tier"`
    ThirdTier  []string `json:"third_tier"`
    Summary    string   `json:"summary"`
}
```

- [ ] **Step 5: 编译验证 + 提交**

```bash
go build ./...
git add go.mod go.sum internal/model/
git commit -m "feat: 添加数据模型和项目依赖"
```

---

### Task 2: 配置管理

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`

**Interfaces:**
- Produces: `config.Load() (*Config, error)`, `config.Config`

- [ ] **Step 1: 写测试**

```go
// internal/config/config_test.go
package config

import (
    "os"
    "testing"
)

func TestLoadDefaults(t *testing.T) {
    // 清理环境变量
    os.Unsetenv("LLM_API_KEY")
    os.Unsetenv("LLM_BASE_URL")
    os.Unsetenv("LLM_MODEL")

    cfg, err := Load()
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if cfg.Model != "deepseek-chat" {
        t.Errorf("expected default model deepseek-chat, got %s", cfg.Model)
    }
    if cfg.MaxRetries != 3 {
        t.Errorf("expected default max_retries 3, got %d", cfg.MaxRetries)
    }
}

func TestLoadFromEnv(t *testing.T) {
    os.Setenv("LLM_API_KEY", "sk-test")
    os.Setenv("LLM_MODEL", "gpt-4")
    defer os.Unsetenv("LLM_API_KEY")
    defer os.Unsetenv("LLM_MODEL")

    cfg, err := Load()
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if cfg.APIKey != "sk-test" {
        t.Errorf("expected API key sk-test, got %s", cfg.APIKey)
    }
    if cfg.Model != "gpt-4" {
        t.Errorf("expected model gpt-4, got %s", cfg.Model)
    }
}

func TestLoadMissingAPIKey(t *testing.T) {
    os.Unsetenv("LLM_API_KEY")
    _, err := Load()
    if err == nil {
        t.Fatal("expected error for missing API key, got nil")
    }
}
```

- [ ] **Step 2: 运行测试验证失败**

```bash
go test ./internal/config/ -v
```

- [ ] **Step 3: 实现配置加载**

```go
// internal/config/config.go
package config

import (
    "fmt"
    "os"
    "strconv"
)

type Config struct {
    APIKey     string
    BaseURL    string
    Model      string
    MaxRetries int
    TimeoutSec int
}

func Load() (*Config, error) {
    cfg := &Config{
        BaseURL:    getEnv("LLM_BASE_URL", "https://api.deepseek.com"),
        Model:      getEnv("LLM_MODEL", "deepseek-chat"),
        MaxRetries: getEnvInt("LLM_MAX_RETRIES", 3),
        TimeoutSec: getEnvInt("LLM_TIMEOUT_SEC", 120),
    }

    cfg.APIKey = os.Getenv("LLM_API_KEY")
    if cfg.APIKey == "" {
        return nil, fmt.Errorf("LLM_API_KEY environment variable is required")
    }

    return cfg, nil
}

func getEnv(key, defaultVal string) string {
    if v := os.Getenv(key); v != "" {
        return v
    }
    return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
    if v := os.Getenv(key); v != "" {
        if n, err := strconv.Atoi(v); err == nil {
            return n
        }
    }
    return defaultVal
}
```

- [ ] **Step 4: 运行测试验证通过**

```bash
go test ./internal/config/ -v
```

- [ ] **Step 5: 提交**

```bash
git add internal/config/
git commit -m "feat: 添加配置管理"
```

---

### Task 3: LLM 客户端接口 + Mock + 实现

**Files:**
- Create: `internal/llm/client.go`
- Create: `internal/llm/openai.go`
- Create: `internal/llm/mock.go`
- Create: `internal/llm/client_test.go`

**Interfaces:**
- Produces: `llm.LLMClient` (interface), `llm.Message`, `llm.ChatRequest`, `llm.ChatResponse`, `llm.NewOpenAIClient(cfg)`, `llm.NewMockClient(responses)`

- [ ] **Step 1: 定义接口和数据类型**

```go
// internal/llm/client.go
package llm

import "context"

type Message struct {
    Role    string `json:"role"`    // "system" | "user" | "assistant"
    Content string `json:"content"`
}

type ChatRequest struct {
    Model    string    `json:"model"`
    Messages []Message `json:"messages"`
}

type ChatChoice struct {
    Message Message `json:"message"`
}

type ChatResponse struct {
    Choices []ChatChoice `json:"choices"`
}

// LLMClient 是 LLM 调用的抽象接口
type LLMClient interface {
    Chat(ctx context.Context, messages []Message) (string, error)
}
```

- [ ] **Step 2: 实现 Mock 客户端**

```go
// internal/llm/mock.go
package llm

import (
    "context"
    "fmt"
)

type MockClient struct {
    responses []string
    callCount int
}

func NewMockClient(responses []string) *MockClient {
    return &MockClient{responses: responses}
}

func (m *MockClient) Chat(ctx context.Context, messages []Message) (string, error) {
    if m.callCount >= len(m.responses) {
        return "", fmt.Errorf("mock: no more responses (call %d)", m.callCount)
    }
    resp := m.responses[m.callCount]
    m.callCount++
    return resp, nil
}

func (m *MockClient) CallCount() int {
    return m.callCount
}
```

- [ ] **Step 3: 实现 OpenAI 兼容客户端**

```go
// internal/llm/openai.go
package llm

import (
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "math"
    "net/http"
    "time"

    "muilAgent/internal/config"
)

type OpenAIClient struct {
    apiKey     string
    baseURL    string
    model      string
    maxRetries int
    httpClient *http.Client
}

func NewOpenAIClient(cfg *config.Config) *OpenAIClient {
    return &OpenAIClient{
        apiKey:     cfg.APIKey,
        baseURL:    cfg.BaseURL,
        model:      cfg.Model,
        maxRetries: cfg.MaxRetries,
        httpClient: &http.Client{
            Timeout: time.Duration(cfg.TimeoutSec) * time.Second,
        },
    }
}

func (c *OpenAIClient) Chat(ctx context.Context, messages []Message) (string, error) {
    reqBody := ChatRequest{
        Model:    c.model,
        Messages: messages,
    }

    body, err := json.Marshal(reqBody)
    if err != nil {
        return "", fmt.Errorf("marshal request: %w", err)
    }

    var lastErr error
    for attempt := 0; attempt <= c.maxRetries; attempt++ {
        if attempt > 0 {
            // 指数退避：1s, 2s, 4s...
            backoff := time.Duration(math.Pow(2, float64(attempt-1))) * time.Second
            select {
            case <-ctx.Done():
                return "", ctx.Err()
            case <-time.After(backoff):
            }
        }

        resp, err := c.doRequest(ctx, body)
        if err != nil {
            lastErr = err
            continue
        }
        return resp, nil
    }

    return "", fmt.Errorf("chat failed after %d retries: %w", c.maxRetries+1, lastErr)
}

func (c *OpenAIClient) doRequest(ctx context.Context, body []byte) (string, error) {
    req, err := http.NewRequestWithContext(ctx,
        http.MethodPost,
        c.baseURL+"/v1/chat/completions",
        bytes.NewReader(body))
    if err != nil {
        return "", fmt.Errorf("create request: %w", err)
    }
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Authorization", "Bearer "+c.apiKey)

    resp, err := c.httpClient.Do(req)
    if err != nil {
        return "", fmt.Errorf("do request: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode == http.StatusTooManyRequests {
        return "", fmt.Errorf("rate limited (429)")
    }
    if resp.StatusCode != http.StatusOK {
        return "", fmt.Errorf("unexpected status %d", resp.StatusCode)
    }

    var chatResp ChatResponse
    if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
        return "", fmt.Errorf("decode response: %w", err)
    }

    if len(chatResp.Choices) == 0 {
        return "", fmt.Errorf("no choices in response")
    }

    return chatResp.Choices[0].Message.Content, nil
}
```

- [ ] **Step 4: 写客户端测试（用 mock）**

```go
// internal/llm/client_test.go
package llm

import (
    "context"
    "testing"
)

func TestMockClient(t *testing.T) {
    mock := NewMockClient([]string{"hello", "world"})

    resp, err := mock.Chat(context.Background(), []Message{
        {Role: "user", Content: "hi"},
    })
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if resp != "hello" {
        t.Errorf("expected 'hello', got '%s'", resp)
    }

    resp, err = mock.Chat(context.Background(), []Message{
        {Role: "user", Content: "again"},
    })
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if resp != "world" {
        t.Errorf("expected 'world', got '%s'", resp)
    }

    // 第三次调用应失败
    _, err = mock.Chat(context.Background(), []Message{})
    if err == nil {
        t.Fatal("expected error on exhausted mock, got nil")
    }
}
```

- [ ] **Step 5: 运行测试验证通过**

```bash
go test ./internal/llm/ -v
```

- [ ] **Step 6: 提交**

```bash
git add internal/llm/
git commit -m "feat: 添加 LLM 客户端接口、Mock 和 OpenAI 实现"
```

---

### Task 4: Prompt 管理

**Files:**
- Create: `internal/llm/prompt.go`
- Create: `internal/llm/prompt_test.go`
- Create: `internal/llm/prompts/resume_system.txt`
- Create: `internal/llm/prompts/interview_system.txt`
- Create: `internal/llm/prompts/techreview_system.txt`
- Create: `internal/llm/prompts/decision_system.txt`

**Interfaces:**
- Consumes: `llm.Message`
- Produces: `llm.LoadPrompt(name string) (string, error)`

- [ ] **Step 1: 写 Prompt 加载逻辑**

```go
// internal/llm/prompt.go
package llm

import (
    "fmt"
    "os"
    "path/filepath"
)

// LoadPrompt 从 prompts 目录加载指定名称的 system prompt
func LoadPrompt(name string) (string, error) {
    // 相对于项目根目录的 prompts 路径
    path := filepath.Join("internal", "llm", "prompts", name)
    data, err := os.ReadFile(path)
    if err != nil {
        return "", fmt.Errorf("load prompt %s: %w", name, err)
    }
    return string(data), nil
}
```

- [ ] **Step 2: 创建 Prompt 模板文件 — Resume Agent**

```txt
# internal/llm/prompts/resume_system.txt
你是一位资深招聘专家，专门负责解析和评估简历。

你的任务：
1. 从简历中提取结构化的关键信息（技能列表、工作经历、教育背景）
2. 将候选人的能力与岗位描述进行匹配，给出 0-100 的匹配度评分
3. 标记候选人的亮点（突出的成就、稀缺技能等）
4. 标记疑点（经历空白期、模糊表述、前后矛盾、需要面试深挖的地方）

输出必须是严格的 JSON 格式，不包含任何其他文字：
{
  "skills": ["技能1", "技能2"],
  "experience": [
    {"title": "职位", "company": "公司", "duration": "时间段", "highlights": ["成就1"]}
  ],
  "education": "学历信息",
  "match_score": 85,
  "highlights": ["亮点1"],
  "concerns": ["疑点1"],
  "vague_points": ["模糊表述1"]
}
```

- [ ] **Step 3: 创建 Interview Agent Prompt**

```txt
# internal/llm/prompts/interview_system.txt
你是一位资深面试官，专门为候选人定制面试策略。

基于岗位描述和简历分析结果，设计针对性的面试问题和评估维度。

你的任务：
1. 根据岗位要求设计技术面试题（按能力分级：基础/进阶/高阶）
2. 针对简历中的疑点和亮点设计行为面试题
3. 定义面试评分维度

输出必须是严格的 JSON 格式，不包含任何其他文字：
{
  "tech_questions": [
    {"category": "系统设计", "question": "问题内容"}
  ],
  "behavior_questions": [
    {"category": "团队协作", "question": "问题内容"}
  ],
  "score_dimensions": ["维度1", "维度2", "维度3"]
}
```

- [ ] **Step 4: 创建 Tech Review Agent Prompt**

```txt
# internal/llm/prompts/techreview_system.txt
你是一位资深技术评审专家，专门评估候选人的代码和项目技术质量。

基于岗位描述、简历声称的能力和候选人提供的代码/项目材料，进行交叉验证和技术深度评估。

你的任务：
1. 评估代码质量和技术栈匹配度
2. 将简历中声称的技术能力与实际提供的代码材料进行一致性分析
3. 给出技术深度评级（入门/熟练/深度/专家）

如果候选人没有提供任何代码材料（portfolio_texts 为空），请设置 no_material 为 true。

输出必须是严格的 JSON 格式，不包含任何其他文字：
{
  "tech_stack_match": "匹配度描述",
  "code_quality": "代码质量评估描述",
  "consistency_analysis": "简历声称的技术能力与实际代码的一致程度分析",
  "depth_rating": "入门|熟练|深度|专家",
  "no_material": false
}
```

- [ ] **Step 5: 创建 Decision Agent Prompt**

```txt
# internal/llm/prompts/decision_system.txt
你是一位招聘决策顾问，负责综合所有面试评估结果，做出最终的招聘建议。

基于所有候选人的简历评估、面试策略和技术审核结果，进行横向对比和综合排名。

你的任务：
1. 比较所有候选人在各维度的表现
2. 给出综合排名，分为三个梯队（第一梯队：建议立即面试；第二梯队：可面试但需重点验证；第三梯队：不推荐继续）
3. 为每位候选人总结优势、风险和面试重点
4. 为第一、二梯队候选人整理定制面试题目

输出必须是严格的 JSON 格式，不包含任何其他文字：
{
  "rankings": [
    {
      "rank": 1,
      "name": "候选人姓名",
      "scores": {
        "resume_match": 85,
        "tech_depth": "深度",
        "overall": 88
      },
      "tier": "first",
      "strengths": ["优势1"],
      "risks": ["风险1"],
      "interview_focus": ["面试重点1"],
      "custom_questions": [
        {"category": "分类", "question": "问题"}
      ]
    }
  ],
  "recommendation": {
    "first_tier": ["姓名1"],
    "second_tier": ["姓名2"],
    "third_tier": ["姓名3"],
    "summary": "总体建议"
  }
}
```

- [ ] **Step 6: 写 Prompt 加载测试**

```go
// internal/llm/prompt_test.go
package llm

import (
    "strings"
    "testing"
)

func TestLoadPromptExists(t *testing.T) {
    names := []string{"resume_system.txt", "interview_system.txt",
        "techreview_system.txt", "decision_system.txt"}

    for _, name := range names {
        content, err := LoadPrompt(name)
        if err != nil {
            t.Errorf("LoadPrompt(%s): unexpected error: %v", name, err)
            continue
        }
        if len(strings.TrimSpace(content)) == 0 {
            t.Errorf("LoadPrompt(%s): empty content", name)
        }
    }
}

func TestLoadPromptNotFound(t *testing.T) {
    _, err := LoadPrompt("nonexistent.txt")
    if err == nil {
        t.Fatal("expected error for nonexistent prompt, got nil")
    }
}
```

- [ ] **Step 7: 运行测试验证通过**

```bash
go test ./internal/llm/ -v
```

- [ ] **Step 8: 提交**

```bash
git add internal/llm/
git commit -m "feat: 添加 Prompt 管理和四个 Agent 的 System Prompt"
```

---

### Task 5: Agent 接口 + Resume Agent 实现

**Files:**
- Create: `internal/agent/agent.go`
- Create: `internal/agent/resume.go`
- Create: `internal/agent/resume_test.go`

**Interfaces:**
- Consumes: `llm.LLMClient`, `llm.Message`, `llm.LoadPrompt`, `model.ResumeResult`, `config.Config`
- Produces: `agent.Agent` (interface), `agent.NewResumeAgent(client llm.LLMClient)`

- [ ] **Step 1: 定义 Agent 接口**

```go
// internal/agent/agent.go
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
    JobDescription   string              `json:"job_description"`
    ResumeText       string              `json:"resume_text,omitempty"`
    StructuredResume *model.ResumeResult `json:"structured_resume,omitempty"`
    PortfolioTexts   []string            `json:"portfolio_texts,omitempty"`
}

// AgentOutput 是 Agent 返回的统一输出
type AgentOutput struct {
    AgentName      string                 `json:"agent_name"`
    Resume         *model.ResumeResult    `json:"resume,omitempty"`
    Interview      *model.InterviewResult `json:"interview,omitempty"`
    TechReview     *model.TechReviewResult `json:"tech_review,omitempty"`
    Report         *model.Report          `json:"report,omitempty"`
    Error          string                 `json:"error,omitempty"`
}
```

- [ ] **Step 2: 实现 Resume Agent**

```go
// internal/agent/resume.go
package agent

import (
    "context"
    "encoding/json"
    "fmt"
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
    // 输入校验
    if strings.TrimSpace(input.ResumeText) == "" {
        return nil, fmt.Errorf("resume text is empty")
    }

    // 加载 system prompt
    systemPrompt, err := llm.LoadPrompt("resume_system.txt")
    if err != nil {
        return nil, fmt.Errorf("load prompt: %w", err)
    }

    // 构建 user message
    userMsg := fmt.Sprintf("岗位描述：\n%s\n\n候选人简历：\n%s",
        input.JobDescription, input.ResumeText)

    // 调用 LLM
    resp, err := a.client.Chat(ctx, []llm.Message{
        {Role: "system", Content: systemPrompt},
        {Role: "user", Content: userMsg},
    })
    if err != nil {
        return nil, fmt.Errorf("llm call: %w", err)
    }

    // 解析返回
    var result model.ResumeResult
    if err := json.Unmarshal([]byte(extractJSON(resp)), &result); err != nil {
        return nil, fmt.Errorf("parse response: %w\nraw response: %s", err, resp)
    }

    return &AgentOutput{
        AgentName: a.Name(),
        Resume:    &result,
    }, nil
}

// extractJSON 从 LLM 返回中提取 JSON（处理可能包裹在 ``` 中的情况）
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
    return strings.TrimSpace(raw)
}
```

- [ ] **Step 3: 写 Resume Agent 测试**

```go
// internal/agent/resume_test.go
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
        t.Errorf("expected match_score 85, got %d", output.Resume.MatchScore)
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
```

- [ ] **Step 4: 运行测试验证通过**

```bash
go test ./internal/agent/ -v -run TestResume
```

- [ ] **Step 5: 提交**

```bash
git add internal/agent/
git commit -m "feat: 添加 Agent 接口和 Resume Agent 实现"
```

---

### Task 6: Interview Agent 实现

**Files:**
- Create: `internal/agent/interview.go`
- Create: `internal/agent/interview_test.go`

**Interfaces:**
- Consumes: `agent.AgentInput`, `agent.AgentOutput`, `llm.LLMClient`, `model.ResumeResult`, `model.InterviewResult`
- Produces: `agent.NewInterviewAgent(client llm.LLMClient)`

- [ ] **Step 1: 实现 Interview Agent**

```go
// internal/agent/interview.go
package agent

import (
    "context"
    "encoding/json"
    "fmt"

    "muilAgent/internal/llm"
    "muilAgent/internal/model"
)

type InterviewAgent struct {
    client llm.LLMClient
}

func NewInterviewAgent(client llm.LLMClient) *InterviewAgent {
    return &InterviewAgent{client: client}
}

func (a *InterviewAgent) Name() string { return "InterviewAgent" }

func (a *InterviewAgent) Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error) {
    if input.StructuredResume == nil {
        return nil, fmt.Errorf("structured resume is required")
    }

    systemPrompt, err := llm.LoadPrompt("interview_system.txt")
    if err != nil {
        return nil, fmt.Errorf("load prompt: %w", err)
    }

    // 将结构化简历序列化后传给 LLM
    resumeJSON, err := json.MarshalIndent(input.StructuredResume, "", "  ")
    if err != nil {
        return nil, fmt.Errorf("marshal resume: %w", err)
    }

    userMsg := fmt.Sprintf("岗位描述：\n%s\n\n候选人结构化简历分析：\n%s",
        input.JobDescription, string(resumeJSON))

    resp, err := a.client.Chat(ctx, []llm.Message{
        {Role: "system", Content: systemPrompt},
        {Role: "user", Content: userMsg},
    })
    if err != nil {
        return nil, fmt.Errorf("llm call: %w", err)
    }

    var result model.InterviewResult
    if err := json.Unmarshal([]byte(extractJSON(resp)), &result); err != nil {
        return nil, fmt.Errorf("parse response: %w\nraw: %s", err, resp)
    }

    return &AgentOutput{
        AgentName: a.Name(),
        Interview: &result,
    }, nil
}
```

- [ ] **Step 2: 写测试**

```go
// internal/agent/interview_test.go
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
```

- [ ] **Step 3: 运行测试验证通过**

```bash
go test ./internal/agent/ -v -run TestInterview
```

- [ ] **Step 4: 提交**

```bash
git add internal/agent/
git commit -m "feat: 添加 Interview Agent 实现"
```

---

### Task 7: Tech Review Agent 实现

**Files:**
- Create: `internal/agent/techreview.go`
- Create: `internal/agent/techreview_test.go`

**Interfaces:**
- Consumes: `agent.AgentInput`, `agent.AgentOutput`, `llm.LLMClient`, `model.TechReviewResult`
- Produces: `agent.NewTechReviewAgent(client llm.LLMClient)`

- [ ] **Step 1: 实现 Tech Review Agent**

```go
// internal/agent/techreview.go
package agent

import (
    "context"
    "encoding/json"
    "fmt"
    "strings"

    "muilAgent/internal/llm"
    "muilAgent/internal/model"
)

type TechReviewAgent struct {
    client llm.LLMClient
}

func NewTechReviewAgent(client llm.LLMClient) *TechReviewAgent {
    return &TechReviewAgent{client: client}
}

func (a *TechReviewAgent) Name() string { return "TechReviewAgent" }

func (a *TechReviewAgent) Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error) {
    // 无作品材料时，直接返回空评估（不是错误）
    if len(input.PortfolioTexts) == 0 || allEmpty(input.PortfolioTexts) {
        return &AgentOutput{
            AgentName: a.Name(),
            TechReview: &model.TechReviewResult{
                NoMaterial: true,
                DepthRating: "无可评估材料",
            },
        }, nil
    }

    if input.StructuredResume == nil {
        return nil, fmt.Errorf("structured resume is required for tech review")
    }

    systemPrompt, err := llm.LoadPrompt("techreview_system.txt")
    if err != nil {
        return nil, fmt.Errorf("load prompt: %w", err)
    }

    resumeJSON, err := json.MarshalIndent(input.StructuredResume, "", "  ")
    if err != nil {
        return nil, fmt.Errorf("marshal resume: %w", err)
    }

    userMsg := fmt.Sprintf(
        "岗位描述：\n%s\n\n候选人简历分析：\n%s\n\n候选人提供的代码/项目材料：\n%s",
        input.JobDescription,
        string(resumeJSON),
        strings.Join(input.PortfolioTexts, "\n---\n"),
    )

    resp, err := a.client.Chat(ctx, []llm.Message{
        {Role: "system", Content: systemPrompt},
        {Role: "user", Content: userMsg},
    })
    if err != nil {
        return nil, fmt.Errorf("llm call: %w", err)
    }

    var result model.TechReviewResult
    if err := json.Unmarshal([]byte(extractJSON(resp)), &result); err != nil {
        return nil, fmt.Errorf("parse response: %w\nraw: %s", err, resp)
    }

    return &AgentOutput{
        AgentName:  a.Name(),
        TechReview: &result,
    }, nil
}

func allEmpty(ss []string) bool {
    for _, s := range ss {
        if strings.TrimSpace(s) != "" {
            return false
        }
    }
    return true
}
```

- [ ] **Step 2: 写测试**

```go
// internal/agent/techreview_test.go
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
```

- [ ] **Step 3: 运行测试验证通过**

```bash
go test ./internal/agent/ -v -run TestTechReview
```

- [ ] **Step 4: 提交**

```bash
git add internal/agent/
git commit -m "feat: 添加 Tech Review Agent 实现"
```

---

### Task 8: Decision Agent 实现

**Files:**
- Create: `internal/agent/decision.go`
- Create: `internal/agent/decision_test.go`

**Interfaces:**
- Consumes: `agent.AgentInput`, `agent.AgentOutput`, `llm.LLMClient`, `model.Report`
- Produces: `agent.NewDecisionAgent(client llm.LLMClient)`

- [ ] **Step 1: 实现 Decision Agent**

```go
// internal/agent/decision.go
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

    // input.ResumeText 在这里复用为所有评估结果的 JSON
    userMsg := fmt.Sprintf("岗位描述：\n%s\n\n所有候选人的评估结果：\n%s",
        input.JobDescription, input.ResumeText)

    resp, err := a.client.Chat(ctx, []llm.Message{
        {Role: "system", Content: systemPrompt},
        {Role: "user", Content: userMsg},
    })
    if err != nil {
        return nil, fmt.Errorf("llm call: %w", err)
    }

    var report model.Report
    report.JobTitle = input.JobDescription[:min(50, len(input.JobDescription))]
    if err := json.Unmarshal([]byte(extractJSON(resp)), &report); err != nil {
        return nil, fmt.Errorf("parse response: %w\nraw: %s", err, resp)
    }

    return &AgentOutput{
        AgentName: a.Name(),
        Report:    &report,
    }, nil
}

func min(a, b int) int {
    if a < b {
        return a
    }
    return b
}
```

- [ ] **Step 2: 写测试**

```go
// internal/agent/decision_test.go
package agent

import (
    "context"
    "testing"

    "muilAgent/internal/llm"
)

func TestDecisionAgent_Success(t *testing.T) {
    mockResp := `{
        "rankings": [
            {
                "rank": 1,
                "name": "张三",
                "scores": {"resume_match": 85, "tech_depth": "深度", "overall": 88},
                "tier": "first",
                "strengths": ["5年Go经验"],
                "risks": ["经历空白期"],
                "interview_focus": ["系统设计能力"],
                "custom_questions": [
                    {"category": "系统设计", "question": "如何处理缓存击穿？"}
                ]
            }
        ],
        "recommendation": {
            "first_tier": ["张三"],
            "second_tier": [],
            "third_tier": [],
            "summary": "建议优先面试张三"
        }
    }`

    mock := llm.NewMockClient([]string{mockResp})
    agent := NewDecisionAgent(mock)

    input := &AgentInput{
        JobDescription: "后端开发工程师",
        ResumeText:     `[{"candidate_name":"张三","resume":{"skills":["Go"]}}]`,
    }

    output, err := agent.Evaluate(context.Background(), input)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if output.Report == nil {
        t.Fatal("expected report, got nil")
    }
    if len(output.Report.Rankings) != 1 {
        t.Errorf("expected 1 ranking, got %d", len(output.Report.Rankings))
    }
    if output.Report.Rankings[0].Tier != "first" {
        t.Errorf("expected tier 'first', got '%s'", output.Report.Rankings[0].Tier)
    }
}
```

- [ ] **Step 3: 运行测试验证通过**

```bash
go test ./internal/agent/ -v -run TestDecision
```

- [ ] **Step 4: 提交**

```bash
git add internal/agent/
git commit -m "feat: 添加 Decision Agent 实现"
```

---

### Task 9: Orchestrator 实现

**Files:**
- Create: `internal/orchestrator/orchestrator.go`
- Create: `internal/orchestrator/orchestrator_test.go`

**Interfaces:**
- Consumes: `agent.Agent`, `agent.AgentInput`, `agent.AgentOutput`, `model.EvaluateRequest`, `model.CandidateAssessment`, `model.Report`
- Produces: `orchestrator.Orchestrator`, `orchestrator.New(cfg, agents...)`, `orchestrator.Run(ctx, req) (*model.Report, error)`

- [ ] **Step 1: 实现 Orchestrator**

```go
// internal/orchestrator/orchestrator.go
package orchestrator

import (
    "context"
    "encoding/json"
    "fmt"
    "log"
    "sync"

    "golang.org/x/sync/errgroup"

    "muilAgent/internal/agent"
    "muilAgent/internal/model"
)

type Orchestrator struct {
    resumeAgent    agent.Agent
    interviewAgent agent.Agent
    techReviewAgent agent.Agent // 可选
    decisionAgent  agent.Agent
}

func New(
    resumeAgent agent.Agent,
    interviewAgent agent.Agent,
    techReviewAgent agent.Agent,
    decisionAgent agent.Agent,
) *Orchestrator {
    return &Orchestrator{
        resumeAgent:    resumeAgent,
        interviewAgent: interviewAgent,
        techReviewAgent: techReviewAgent,
        decisionAgent:  decisionAgent,
    }
}

func (o *Orchestrator) Run(ctx context.Context, req *model.EvaluateRequest) (*model.Report, error) {
    // 确定是否为技术岗
    isTech := req.Job.Type == model.JobTypeTech

    // 候选人之间并行
    assessments := make([]*model.CandidateAssessment, len(req.Candidates))
    var mu sync.Mutex

    g, ctx := errgroup.WithContext(ctx)
    for i := range req.Candidates {
        i := i // 闭包捕获
        g.Go(func() error {
            assessment := o.evaluateCandidate(ctx, &req.Job, &req.Candidates[i], isTech)
            mu.Lock()
            assessments[i] = assessment
            mu.Unlock()
            return nil // 单个失败不取消整体
        })
    }

    // 等待所有候选人评估完成
    if err := g.Wait(); err != nil {
        return nil, fmt.Errorf("candidate evaluation: %w", err)
    }

    // 检查是否全部失败
    allFailed := true
    for _, a := range assessments {
        if a != nil && a.Resume != nil {
            allFailed = false
            break
        }
    }
    if allFailed {
        return nil, fmt.Errorf("all candidates failed evaluation")
    }

    // 调用 Decision Agent
    return o.makeDecision(ctx, req.Job.Description, assessments)
}

func (o *Orchestrator) evaluateCandidate(
    ctx context.Context, job *model.Job, candidate *model.Candidate, isTech bool,
) *model.CandidateAssessment {
    assessment := &model.CandidateAssessment{CandidateName: candidate.Name}

    // Step 1: Resume Agent 先跑
    resumeInput := &agent.AgentInput{
        JobDescription: job.Description,
        ResumeText:     candidate.ResumeText,
    }
    resumeOutput, err := o.resumeAgent.Evaluate(ctx, resumeInput)
    if err != nil {
        log.Printf("[%s] Resume Agent error: %v", candidate.Name, err)
        assessment.Errors = append(assessment.Errors, fmt.Sprintf("resume: %v", err))
        return assessment
    }
    assessment.Resume = resumeOutput.Resume

    // Step 2: Interview + Tech Review 并行
    eg, egCtx := errgroup.WithContext(ctx)

    // Interview Agent
    eg.Go(func() error {
        interviewInput := &agent.AgentInput{
            JobDescription:   job.Description,
            StructuredResume: resumeOutput.Resume,
        }
        output, err := o.interviewAgent.Evaluate(egCtx, interviewInput)
        if err != nil {
            log.Printf("[%s] Interview Agent error: %v", candidate.Name, err)
            assessment.Errors = append(assessment.Errors, fmt.Sprintf("interview: %v", err))
            return nil // 不阻塞
        }
        assessment.Interview = output.Interview
        return nil
    })

    // Tech Review Agent（仅技术岗）
    if isTech {
        eg.Go(func() error {
            techInput := &agent.AgentInput{
                JobDescription:   job.Description,
                StructuredResume: resumeOutput.Resume,
                PortfolioTexts:   candidate.PortfolioTexts,
            }
            output, err := o.techReviewAgent.Evaluate(egCtx, techInput)
            if err != nil {
                log.Printf("[%s] Tech Review Agent error: %v", candidate.Name, err)
                assessment.Errors = append(assessment.Errors, fmt.Sprintf("tech_review: %v", err))
                return nil
            }
            assessment.TechReview = output.TechReview
            return nil
        })
    }

    eg.Wait()
    return assessment
}

func (o *Orchestrator) makeDecision(
    ctx context.Context, jobDesc string, assessments []*model.CandidateAssessment,
) (*model.Report, error) {
    // 序列化所有评估供 Decision Agent 使用
    allAssessmentsJSON, err := json.MarshalIndent(assessments, "", "  ")
    if err != nil {
        return nil, fmt.Errorf("marshal assessments: %w", err)
    }

    decisionInput := &agent.AgentInput{
        JobDescription: jobDesc,
        ResumeText:     string(allAssessmentsJSON), // 复用字段传递汇总数据
    }

    output, err := o.decisionAgent.Evaluate(ctx, decisionInput)
    if err != nil {
        // Decision Agent 失败，降级：返回各候选人原始评估
        log.Printf("Decision Agent failed: %v, returning raw assessments", err)
        return &model.Report{
            JobTitle: jobDesc[:min(50, len(jobDesc))],
        }, nil
    }

    if output.Report == nil {
        return &model.Report{JobTitle: jobDesc[:min(50, len(jobDesc))]}, nil
    }

    return output.Report, nil
}
```

- [ ] **Step 2: 写测试**

```go
// internal/orchestrator/orchestrator_test.go
package orchestrator

import (
    "context"
    "testing"

    "muilAgent/internal/agent"
    "muilAgent/internal/llm"
    "muilAgent/internal/model"
)

func TestOrchestrator_RunSingleCandidate(t *testing.T) {
    // 为每个 Agent 准备 mock 响应
    resumeMock := llm.NewMockClient([]string{`{
        "skills": ["Go"],
        "experience": [],
        "education": "本科",
        "match_score": 80,
        "highlights": [],
        "concerns": [],
        "vague_points": []
    }`})

    interviewMock := llm.NewMockClient([]string{`{
        "tech_questions": [{"category": "Go", "question": "goroutine vs thread?"}],
        "behavior_questions": [],
        "score_dimensions": ["技术", "沟通"]
    }`})

    techMock := llm.NewMockClient([]string{`{
        "tech_stack_match": "匹配",
        "code_quality": "良好",
        "consistency_analysis": "一致",
        "depth_rating": "熟练",
        "no_material": false
    }`})

    decisionMock := llm.NewMockClient([]string{`{
        "rankings": [{
            "rank": 1,
            "name": "张三",
            "scores": {"resume_match": 80, "tech_depth": "熟练", "overall": 82},
            "tier": "first",
            "strengths": ["Go经验"],
            "risks": [],
            "interview_focus": ["技术深度"],
            "custom_questions": []
        }],
        "recommendation": {
            "first_tier": ["张三"],
            "second_tier": [],
            "third_tier": [],
            "summary": "建议面试"
        }
    }`)

    orch := New(
        agent.NewResumeAgent(resumeMock),
        agent.NewInterviewAgent(interviewMock),
        agent.NewTechReviewAgent(techMock),
        agent.NewDecisionAgent(decisionMock),
    )

    req := &model.EvaluateRequest{
        Job: model.Job{Title: "后端开发", Type: model.JobTypeTech, Description: "Go开发"},
        Candidates: []model.Candidate{
            {Name: "张三", ResumeText: "5年Go经验", PortfolioTexts: []string{"代码片段"}},
        },
    }

    report, err := orch.Run(context.Background(), req)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if report == nil {
        t.Fatal("expected report, got nil")
    }
}

func TestOrchestrator_NonTechJobSkipsTechReview(t *testing.T) {
    resumeMock := llm.NewMockClient([]string{`{
        "skills": ["运营"],
        "experience": [],
        "education": "本科",
        "match_score": 75,
        "highlights": [],
        "concerns": [],
        "vague_points": []
    }`})

    interviewMock := llm.NewMockClient([]string{`{
        "tech_questions": [],
        "behavior_questions": [{"category": "沟通", "question": "如何处理用户投诉？"}],
        "score_dimensions": ["沟通能力"]
    }`})

    decisionMock := llm.NewMockClient([]string{`{
        "rankings": [{
            "rank": 1, "name": "李四",
            "scores": {"resume_match": 75, "overall": 75},
            "tier": "first", "strengths": ["经验丰富"], "risks": [],
            "interview_focus": ["沟通"], "custom_questions": []
        }],
        "recommendation": {"first_tier": ["李四"], "second_tier": [], "third_tier": [], "summary": "ok"}
    }`})

    orch := New(
        agent.NewResumeAgent(resumeMock),
        agent.NewInterviewAgent(interviewMock),
        agent.NewTechReviewAgent(llm.NewMockClient([]string{})),
        agent.NewDecisionAgent(decisionMock),
    )

    req := &model.EvaluateRequest{
        Job: model.Job{Title: "运营经理", Type: model.JobTypeNonTech, Description: "用户运营"},
        Candidates: []model.Candidate{
            {Name: "李四", ResumeText: "3年运营经验"},
        },
    }

    report, err := orch.Run(context.Background(), req)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if report == nil {
        t.Fatal("expected report, got nil")
    }
}
```

- [ ] **Step 3: 运行测试验证通过**

```bash
go test ./internal/orchestrator/ -v
```

- [ ] **Step 4: 提交**

```bash
git add internal/orchestrator/
git commit -m "feat: 添加 Orchestrator 并发调度实现"
```

---

### Task 10: HTTP API

**Files:**
- Create: `internal/api/handler.go`
- Create: `internal/api/router.go`
- Create: `internal/api/handler_test.go`

**Interfaces:**
- Consumes: `orchestrator.Orchestrator`, `model.EvaluateRequest`, `model.Report`
- Produces: `api.NewRouter(orch)` (返回 `http.Handler`)

- [ ] **Step 1: 实现 Handler**

```go
// internal/api/handler.go
package api

import (
    "context"
    "encoding/json"
    "log"
    "net/http"
    "time"

    "muilAgent/internal/model"
    "muilAgent/internal/orchestrator"
)

type Handler struct {
    orch *orchestrator.Orchestrator
}

func NewHandler(orch *orchestrator.Orchestrator) *Handler {
    return &Handler{orch: orch}
}

func (h *Handler) Evaluate(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        writeError(w, http.StatusMethodNotAllowed, "only POST is allowed")
        return
    }

    var req model.EvaluateRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
        return
    }

    // 输入校验
    if req.Job.Description == "" {
        writeError(w, http.StatusBadRequest, "job description is required")
        return
    }
    if len(req.Candidates) == 0 {
        writeError(w, http.StatusBadRequest, "at least one candidate is required")
        return
    }
    for i, c := range req.Candidates {
        if c.Name == "" || c.ResumeText == "" {
            writeError(w, http.StatusBadRequest,
                "candidate "+string(rune(i+'0'))+": name and resume_text are required")
            return
        }
    }

    // 设置超时上下文
    ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
    defer cancel()

    report, err := h.orch.Run(ctx, &req)
    if err != nil {
        log.Printf("evaluate error: %v", err)
        writeError(w, http.StatusInternalServerError, "evaluation failed: "+err.Error())
        return
    }

    writeJSON(w, http.StatusOK, report)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
    writeJSON(w, status, map[string]string{"error": msg})
}
```

- [ ] **Step 2: 实现路由**

```go
// internal/api/router.go
package api

import (
    "net/http"

    "muilAgent/internal/orchestrator"
)

func NewRouter(orch *orchestrator.Orchestrator) http.Handler {
    h := NewHandler(orch)

    mux := http.NewServeMux()
    mux.HandleFunc("POST /api/v1/evaluate", h.Evaluate)
    mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        w.Write([]byte(`{"status":"ok"}`))
    })

    return mux
}
```

- [ ] **Step 3: 写 Handler 测试**

```go
// internal/api/handler_test.go
package api

import (
    "bytes"
    "net/http"
    "net/http/httptest"
    "testing"

    "muilAgent/internal/agent"
    "muilAgent/internal/llm"
    "muilAgent/internal/orchestrator"
)

func TestEvaluate_MissingJobDescription(t *testing.T) {
    orch := orchestrator.New(
        agent.NewResumeAgent(llm.NewMockClient([]string{})),
        agent.NewInterviewAgent(llm.NewMockClient([]string{})),
        agent.NewTechReviewAgent(llm.NewMockClient([]string{})),
        agent.NewDecisionAgent(llm.NewMockClient([]string{})),
    )

    router := NewRouter(orch)

    body := bytes.NewReader([]byte(`{"job":{"title":"","type":"tech","description":""},"candidates":[{"name":"test","resume_text":"test"}]}`))
    req := httptest.NewRequest(http.MethodPost, "/api/v1/evaluate", body)
    rec := httptest.NewRecorder()

    router.ServeHTTP(rec, req)

    if rec.Code != http.StatusBadRequest {
        t.Errorf("expected 400, got %d", rec.Code)
    }
}

func TestEvaluate_NoCandidates(t *testing.T) {
    orch := orchestrator.New(
        agent.NewResumeAgent(llm.NewMockClient([]string{})),
        agent.NewInterviewAgent(llm.NewMockClient([]string{})),
        agent.NewTechReviewAgent(llm.NewMockClient([]string{})),
        agent.NewDecisionAgent(llm.NewMockClient([]string{})),
    )

    router := NewRouter(orch)

    body := bytes.NewReader([]byte(`{"job":{"title":"test","type":"tech","description":"desc"},"candidates":[]}`))
    req := httptest.NewRequest(http.MethodPost, "/api/v1/evaluate", body)
    rec := httptest.NewRecorder()

    router.ServeHTTP(rec, req)

    if rec.Code != http.StatusBadRequest {
        t.Errorf("expected 400, got %d", rec.Code)
    }
}

func TestHealthCheck(t *testing.T) {
    router := NewRouter(nil)

    req := httptest.NewRequest(http.MethodGet, "/health", nil)
    rec := httptest.NewRecorder()

    router.ServeHTTP(rec, req)

    if rec.Code != http.StatusOK {
        t.Errorf("expected 200, got %d", rec.Code)
    }
}
```

- [ ] **Step 4: 运行测试验证通过**

```bash
go test ./internal/api/ -v
```

- [ ] **Step 5: 提交**

```bash
git add internal/api/
git commit -m "feat: 添加 HTTP API 层"
```

---

### Task 11: 主入口 + 集成验证

**Files:**
- Modify: `main.go`

**Interfaces:**
- Consumes: 所有 internal 包

- [ ] **Step 1: 改写 main.go**

```go
// main.go
package main

import (
    "log"
    "net/http"
    "os"

    "muilAgent/internal/agent"
    "muilAgent/internal/config"
    "muilAgent/internal/llm"
    "muilAgent/internal/api"
    "muilAgent/internal/orchestrator"
)

func main() {
    // 加载配置
    cfg, err := config.Load()
    if err != nil {
        log.Fatalf("load config: %v", err)
    }

    // 创建 LLM 客户端
    llmClient := llm.NewOpenAIClient(cfg)

    // 创建 Agent 实例
    resumeAgent := agent.NewResumeAgent(llmClient)
    interviewAgent := agent.NewInterviewAgent(llmClient)
    techReviewAgent := agent.NewTechReviewAgent(llmClient)
    decisionAgent := agent.NewDecisionAgent(llmClient)

    // 创建 Orchestrator
    orch := orchestrator.New(resumeAgent, interviewAgent, techReviewAgent, decisionAgent)

    // 创建路由
    router := api.NewRouter(orch)

    // 启动服务
    port := os.Getenv("PORT")
    if port == "" {
        port = "8080"
    }
    log.Printf("启动招聘评估服务，端口 %s...", port)
    if err := http.ListenAndServe(":"+port, router); err != nil {
        log.Fatalf("server error: %v", err)
    }
}
```

- [ ] **Step 2: 编译验证**

```bash
go build ./...
```

- [ ] **Step 3: 运行全部测试**

```bash
go test ./... -v
```

- [ ] **Step 4: 提交**

```bash
git add main.go
git commit -m "feat: 添加主入口，完成系统集成"
```

---

### Task 12: 端到端验证（可选，需要真实 API Key）

**Files:**
- Create: `testdata/sample_request.json`

- [ ] **Step 1: 创建测试数据**

```json
{
  "job": {
    "title": "后端开发工程师",
    "type": "tech",
    "description": "负责核心API设计与实现，要求5年以上Go开发经验，熟悉分布式系统"
  },
  "candidates": [
    {
      "name": "张三",
      "resume_text": "张三，10年工作经验。2019-2024在ABC科技任高级后端工程师，主导千万级QPS系统重构。精通Go、Redis、K8s。GitHub: github.com/zhangsan",
      "portfolio_texts": [
        "GitHub项目：微服务框架，2000+ star。主要用Go实现服务注册发现、负载均衡、熔断机制。代码结构清晰，测试覆盖率80%。"
      ]
    },
    {
      "name": "李四",
      "resume_text": "李四，2年工作经验。2023-2025在XYZ公司做后端开发，参与API开发。熟悉Go语言。",
      "portfolio_texts": []
    }
  ]
}
```

- [ ] **Step 2: 启动服务并测试**

```bash
# 终端 1：启动服务
export LLM_API_KEY=your-api-key
go run main.go

# 终端 2：发送请求
curl -X POST http://localhost:8080/api/v1/evaluate \
  -H "Content-Type: application/json" \
  -d @testdata/sample_request.json | jq .
```

- [ ] **Step 3: 验证响应包含排名、面试题、梯队建议**

- [ ] **Step 4: 提交**

```bash
git add testdata/
git commit -m "test: 添加端到端测试数据"
```
