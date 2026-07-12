# Tech Review Agent ReAct 升级设计

> 让 TechReviewAgent 真正访问候选人的源码/作品集链接，通过 GitHub API 读取真实代码进行技术能力验证和反作弊检测。

**日期：** 2026-07-12
**状态：** 已批准

---

## 1. 目标

当前 TechReviewAgent 只通过 LLM 对传入的文本材料（`PortfolioTexts`）进行"凭空"评价，从未真正访问候选人的代码仓库。本次升级将：

1. 新增候选人的 URL 输入通道（手动填写 + 简历自动提取）
2. 为 TechReviewAgent 实现 ReAct 循环 —— LLM 自主决定调用工具的顺序
3. 提供 4 个工具：`fetch_url`、`github_list_dir`、`github_get_file`、`github_commits`
4. 按"README → 核心源码 → 交叉比对 → 反作弊"策略验证技术真实性
5. 输出包含代码证据和反作弊标记的 `TechReviewResult`

---

## 2. 数据模型变更

### 2.1 internal/model/candidate.go

```go
type Candidate struct {
    Name           string   `json:"name"`
    ResumeText     string   `json:"resume_text"`
    PortfolioURLs  []string `json:"portfolio_urls,omitempty"`  // 新增：手动填写的链接
    PortfolioTexts []string `json:"portfolio_texts,omitempty"` // 保留：粘贴的文本
}
```

### 2.2 backend/internal/model/candidate.go

```go
type CandidateModel struct {
    // ...现有字段...
    PortfolioURLs  datatypes.JSON `gorm:"type:json" json:"portfolio_urls"`   // 新增
    PortfolioTexts datatypes.JSON `gorm:"type:json" json:"portfolio_texts"`  // 新增
}

type CreateCandidateRequest struct {
    Name          string   `json:"name"`
    ResumeText    string   `json:"resume_text"`
    PortfolioURLs []string `json:"portfolio_urls,omitempty"`  // 新增
    PortfolioTexts []string `json:"portfolio_texts,omitempty"` // 新增
}
```

### 2.3 internal/model/assessment.go

```go
type TechReviewResult struct {
    TechStackMatch      string         `json:"tech_stack_match"`
    CodeQuality         string         `json:"code_quality"`
    ConsistencyAnalysis string         `json:"consistency_analysis"`
    DepthRating         string         `json:"depth_rating"`
    NoMaterial          bool           `json:"no_material"`
    // 新增字段
    URLsAnalyzed        []string       `json:"urls_analyzed,omitempty"`
    AntiCheatFlags      []string       `json:"anti_cheat_flags,omitempty"`
    Evidence            []CodeEvidence `json:"evidence,omitempty"`
}

type CodeEvidence struct {
    URL      string `json:"url"`
    FilePath string `json:"file_path"`
    Finding  string `json:"finding"`
}
```

### 2.4 数据库迁移

```sql
ALTER TABLE candidates ADD COLUMN portfolio_urls JSON;
ALTER TABLE candidates ADD COLUMN portfolio_texts JSON;
```

---

## 3. ReAct 引擎 & 工具框架

### 3.1 核心架构

```
TechReviewAgent.Evaluate()
  └─ runReAct(ctx, messages, tools, maxIter=10)
       │
       ├─ [循环] LLM.Chat(messages) → 解析 JSON
       │   ├─ 有 "final_answer" → 解析 → TechReviewResult → 返回
       │   ├─ 有 "action" → tool.Execute(input) → observation → 追加到 messages
       │   └─ 解析失败 → observation error → 追加到 messages，继续循环
       └─ 超过 maxIter → 返回已有结果 + 截断标记
```

### 3.2 协议设计

LLM 每轮必须输出严格 JSON，两种类型互斥：

**调用工具时：**
```json
{
  "thought": "先读 README 理解项目定位...",
  "action": "github_get_file",
  "input": {"repo": "owner/repo", "path": "README.md"}
}
```

**返回最终结论时：**
```json
{
  "thought": "已读取 3 个核心源文件，验证了项目功能实现，现在给出评估结论",
  "final_answer": {
    "tech_stack_match": "...",
    "code_quality": "...",
    "consistency_analysis": "...",
    "depth_rating": "深度",
    "no_material": false,
    "urls_analyzed": ["https://github.com/..."],
    "anti_cheat_flags": [],
    "evidence": [{"url": "...", "file_path": "src/main.go", "finding": "..."}]
  }
}
```

存在 `action` 字段则继续循环；存在 `final_answer` 则终止循环。

### 3.3 工具接口 (`internal/agent/tool.go`)

```go
type Tool interface {
    Name() string
    Description() string       // 给 LLM 看的
    Parameters() map[string]any // JSON Schema parameters
    Execute(ctx context.Context, input map[string]any) (string, error)
}
```

### 3.4 四个工具 (`internal/agent/tools/`)

底层用 **GitHub REST API**（无 token 60 req/h，有 token 5000 req/h），接受两种输入格式：
- 完整 URL 字符串：工具内部解析出 owner/repo/path
- 结构化参数：`{"repo": "owner/repo", "path": "..."}`

| 工具 | API | 返回 |
|------|-----|------|
| `fetch_url` | HTTP GET | 网页/原始文件内容，超过 64KB 截断 |
| `github_list_dir` | `GET /repos/{r}/contents/{p}` | 文件名 + 类型列表 |
| `github_get_file` | `GET /repos/{r}/contents/{p}`（Base64 解码）或 raw URL | 源码文本 |
| `github_commits` | `GET /repos/{r}/commits?per_page=20` | 最近 20 条提交记录 |

每个工具：
- 统一处理 GitHub URL 解析（`github.com/owner/repo/blob/branch/path` → owner/repo + branch + path）
- 超时 30 秒
- 错误以自然语言 observation 回传 LLM（不中断循环）
- 支持可选 GitHub token（`config.GitHubToken`，header `Authorization: Bearer <token>`）

### 3.5 ReAct 引擎 (`internal/agent/react.go`)

```go
type ReActConfig struct {
    MaxIterations int           // 默认 10
    ToolTimeout   time.Duration // 默认 30s
}

func runReAct(
    ctx context.Context,
    client llm.LLMClient,
    systemPrompt string,
    userPrompt string,
    tools map[string]Tool,
    config ReActConfig,
) (*model.TechReviewResult, error)
```

行为：
- 循环最多 `config.MaxIterations` 轮
- 每轮重新构建 messages（system + user + 历史 action/observation 对）
- 从 LLM 响应中提取 JSON（用现有 `extractJSON`）
- `action` 匹配工具 → 执行 → observation 以 `user` role 追加
- 任何解析/执行错误也以 observation 回传，不中断循环
- 达到最大迭代数仍无 `final_answer`：返回已有内容，`anti_cheat_flags` 追加 `"ReAct truncated at max iterations"`

---

## 4. System Prompt 重设计

`internal/llm/prompts/techreview_system.txt` 替换为以下内容，包含完整的角色定义、工具声明、输出协议、验证策略和反作弊规则。

核心要素：
- **原则**：必须先看代码再下结论，绝不凭空评价
- **工具清单**：4 个工具的完整 JSON Schema
- **输出协议**：每次只输出一个 action JSON 或 final_answer JSON
- **验证策略引导**：
  1. 先 `github_list_dir` 看目录结构，定位 README
  2. `github_get_file` 读 README，理解项目功能
  3. 抽取 1-3 个核心源码文件读取，验证功能是否真实实现
  4. 与简历声称交叉比对
  5. `github_commits` 检查提交历史
- **反作弊提示**：只有 README 没有实现、一次性 import 提交、fork 冒充原创、package.json 是唯一证据
- **最终输出**：`final_answer` 包含 `evidence` 数组（URL + 文件路径 + 发现）

完整 prompt 见实现文件。

---

## 5. URL 输入与提取

### 5.1 URL 提取器 (`internal/extractor/url.go`)

```go
func ExtractURLs(text string) []string
```

策略：
1. 正则匹配 `https?://[^\s]+`
2. 过滤掉常见非代码平台域名（linkedin.com, zhaopin.com, indeed.com ...）
3. 保留代码托管平台域名：`github.com`, `gitlab.com`, `gitee.com`, `bitbucket.org` 及自托管 GitLab（`git.*.com` 模式）
4. 去重

### 5.2 URL 来源优先级

在 evaluator 中：
```go
if len(candidate.PortfolioURLs) > 0 {
    // 用户手动填了链接 → 直接用
} else {
    // 尝试从简历文本提取
    urls := ExtractURLs(candidate.ResumeText)
    candidate.PortfolioURLs = urls
}
// 如果最终 portfolio_urls 和 portfolio_texts 都为空 → TechReviewAgent 直接返回 NoMaterial
```

---

## 6. 后端集成变更

### 6.1 evaluator.go 不再硬编码空 PortfolioTexts

```go
// 修改前：PortfolioTexts: []string{}, // V1 无作品集
// 修改后：
agentCandidate := &agentmodel.Candidate{
    Name:          candidate.Name,
    ResumeText:    candidate.ResumeText,
    PortfolioURLs: parseJSONArray(candidate.PortfolioURLs),
    PortfolioTexts: parseJSONArray(candidate.PortfolioTexts),
}
```

### 6.2 TechReviewAgent 构造变更

当前 `NewTechReviewAgent(client llm.LLMClient)` 保持不变，但需要增加 tools 注册。新增可选参数：

```go
func NewTechReviewAgent(client llm.LLMClient, ghToken string) *TechReviewAgent
```

### 6.3 Orchestrator 无需变动

ReAct 循环是 Agent 内部行为。TechReviewAgent 仍实现 `Agent` 接口，`Evaluate()` 签名不变。Orchestrator 无感知。

### 6.4 新增配置项

```go
// config.go
GitHubToken string // 可选，用于提升 API rate limit（60 → 5000 req/h）
```

`.env` 新增：
```
GITHUB_TOKEN=ghp_xxx  # 可选
```

---

## 7. 前端变更

### 7.1 CandidateDetailDrawer.vue — 新增链接字段

- 上传候选人表单新增"作品/源码链接"输入框（支持多 URL，逗号或换行分隔）
- 新增"代码/README 文本"输入框（textarea）

### 7.2 JobDetail.vue — 展示反作弊标记

- 报告 dashboard 中新增 Tech Review 列，展示：
  - 技术深度评级
  - 实际访问的 URL 数量
  - 反作弊标记（如有，标红）

### 7.3 types/index.ts 同步更新

- 新增 `CodeEvidence` 接口
- 更新 `TechReviewResult` 接口
- 更新 `CreateCandidatePayload` 接口

---

## 8. 文件清单

| 操作 | 文件 | 说明 |
|------|------|------|
| 新建 | `internal/agent/tool.go` | Tool 接口定义 |
| 新建 | `internal/agent/tools/fetch_url.go` | `fetch_url` 工具 |
| 新建 | `internal/agent/tools/github_list_dir.go` | `github_list_dir` 工具 |
| 新建 | `internal/agent/tools/github_get_file.go` | `github_get_file` 工具 |
| 新建 | `internal/agent/tools/github_commits.go` | `github_commits` 工具 |
| 新建 | `internal/agent/tools/github_client.go` | GitHub API 请求封装 |
| 新建 | `internal/agent/react.go` | ReAct 循环引擎 |
| 新建 | `internal/extractor/url.go` | URL 提取器 |
| 修改 | `internal/agent/techreview.go` | 集成 ReAct 循环 |
| 修改 | `internal/llm/prompts/techreview_system.txt` | 完整重写系统提示词 |
| 修改 | `internal/model/assessment.go` | TechReviewResult 扩展 |
| 修改 | `internal/model/candidate.go` | PortfolioURLs 字段 |
| 修改 | `internal/config/config.go` | GitHubToken 配置 |
| 修改 | `backend/internal/model/candidate.go` | DB 字段 + CreateCandidateRequest |
| 修改 | `backend/internal/api/evaluator.go` | 不再硬编码空 portfolio |
| 修改 | `backend/internal/api/handler_candidates.go` | 接受 portfolio_urls / portfolio_texts |
| 修改 | `backend/main.go` | 传递 GitHub token 给 agent |
| 修改 | `frontend/src/types/index.ts` | 类型同步 |
| 修改 | `frontend/src/components/CandidateDetailDrawer.vue` | 新增输入框 |
| 修改 | `frontend/src/views/JobDetail.vue` | 展示 tech review 详情 |
| 修改 | `.gitignore` | 确保 `.env` 已忽略 |

---

## 9. 约束与边界

- GitHub 公开仓库无需 token，但 rate limit 为 60 req/h/IP
- 私有仓库需 GitHub token，hiring manager 须在 .env 中配置
- 每个候选人的 ReAct 循环最多 10 轮，每轮一次工具调用 = 最多 10 次 API 调用
- 工具调用超时 30 秒，单次工具网络错误不中断循环
- ReAct 整个循环纳入现有的 5 分钟 async evaluation timeout
- `PortfolioTexts`（粘贴文本）仍然保留，用于非 GitHub 平台（如个人博客技术文章）或 GitLab/Gitee 私有部署
- 如果两个来源都为空，跳过 Tech Review（现有行为，NoMaterial）
