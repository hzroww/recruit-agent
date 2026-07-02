# 智能招聘评估系统 — 设计文档

**日期：** 2026-06-30
**状态：** 待评审

---

## 1. 项目概述

一个基于多 Agent 协同的智能招聘评估系统。用户提交岗位描述和多份候选人简历，系统自动产出可指导面试决策的综合评估报告。

**核心价值：** 模拟真实招聘中多方会审的天然过程——简历筛选、面试策略、技术审核由不同 Agent 独立并行判断，最后综合决策，避免单一视角偏差。

**技术目标：**
- 全 Go 技术栈，不依赖 Python
- 直接调用 LLM API（OpenAI 兼容协议），不引入重型 Agent 框架
- 利用 Go goroutine 实现候选人并行 + Agent 并行

---

## 2. 架构总览

### 2.1 架构图

```
用户提交（岗位JD + N份简历 + 作品集链接）
              │
              ▼
    ┌─────────────────────┐
    │   Orchestrator      │
    │   (纯调度，不加工数据) │
    └──────┬──────────────┘
           │
           │  候选人之间并行
           │
           ▼
    ┌──────────────────────┐
    │  每个候选人内部：      │
    │                      │
    │  Resume Agent（先跑） │
    │  结构化提取 + 匹配    │
    │      │               │
    │      ├──────────────┐│
    │      ▼              ▼│
    │  Interview     Tech Review
    │  Agent         Agent
    │  (用结构化简历) (可选)
    │      │         │     │
    │      └────┬────┘     │
    └───────────┼──────────┘
                │  每人的 2~3 份评估报告
                ▼
      ┌─────────────────────┐
      │   Decision Agent    │
      │   横向对比 + 排名    │
      │   + 面试建议         │
      └─────────────────────┘
                │
                ▼
        最终评估报告
```

### 2.2 Agent 协作模式

**候选人之间并行；每个候选人内部 Resume 先行，Interview + Tech Review 随后并行。**

- Orchestrator 为每个候选人启动一个 goroutine
- 候选人内部：Resume Agent 先跑（~几百毫秒），输出结构化简历
- Resume 完成后，Interview Agent 和 Tech Review Agent 并行执行
- 所有结果通过 channel 汇总
- 最后 Decision Agent 汇总所有候选人，做横向对比，生成综合报告

---

## 3. Agent 职责定义

所有 Agent 实现统一接口，采用 **Direct Structured Evaluation** 模式：
- 输入一次性给齐，Agent 不调外部工具、不循环
- Prompt 要求 Chain-of-Thought 分析后输出结构化 JSON
- 返回反序列化为强类型 Go struct

### 3.1 Agent 接口

```go
type Agent interface {
    Name() string
    Evaluate(ctx context.Context, input *AgentInput) (*AgentOutput, error)
}
```

### 3.2 Resume Agent（简历评估）

| 项 | 说明 |
|---|---|
| **职责** | 解析原始简历，提取结构化信息（技能/经验/学历），与岗位做匹配度评分，标记疑点和亮点 |
| **输入** | 岗位 JD + 单个候选人原始简历文本 |
| **输出** | 结构化简历摘要；岗位匹配度评分（0-100）；疑点和亮点标记 |
| **不做的事** | 不做候选人横向对比（Decision Agent 的事）；不评价技术深度（Tech Review 的事）；不出面试题 |

### 3.3 Interview Agent（面试策略）

| 项 | 说明 |
|---|---|
| **职责** | 基于 Resume Agent 的结构化简历结果，为候选人定制面试问题和评估维度 |
| **输入** | 岗位 JD + Resume Agent 输出的结构化简历（含疑点/亮点标记） |
| **输出** | 针对性技术问题（按能力分级）；行为面试题（针对疑点/亮点）；面试评分维度表 |
| **不做的事** | 不重新解析/评估简历内容；不做最终决策 |
| **依赖** | 同一候选人的 Resume Agent 必须先完成 |

### 3.4 Tech Review Agent（技术审核 / 可选）

| 项 | 说明 |
|---|---|
| **职责** | 评估候选人提交的代码/项目材料的技术深度和真实性 |
| **输入** | 岗位 JD + Resume Agent 输出的结构化简历 + 作品材料文本（用户手动粘贴的代码片段/项目 README 等，由 Orchestrator 传入） |
| **输出** | 技术栈匹配度；代码质量评估；简历声称 vs 材料一致性分析；技术深度评级 |
| **启用条件** | 岗位类型为技术岗时启用，非技术岗跳过 |
| **依赖** | Resume Agent 先完成；无作品材料时返回 "无可评估材料" |
| **V1 模式** | Direct Structured Evaluation——只分析传入的文本 |
| **计划升级** | 升级为 ReAct 模式，增加 fetch_repo_structure / fetch_file_content 工具，Agent 自己从 GitHub 抓代码分析 |

### 3.5 Decision Agent（综合决策）

| 项 | 说明 |
|---|---|
| **职责** | 汇总所有候选人评估，做横向对比，生成排名和决策建议 |
| **输入** | 所有候选人的全部评估报告 |
| **输出** | 候选人综合排名（含排名依据）；每人优势/风险总结；面试优先级建议（分梯队）；最终评估报告 |
| **核心能力** | 横向对比候选人各维度差异；识别矛盾（如简历评分高但技术审核低）；加权综合；给出可解释的推荐理由 |
| **依赖** | 所有候选人的所有 Agent 评估完成后执行 |

### 3.6 岗位类型与 Agent 组合

| 岗位类型 | 启用的 Agent |
|----------|-------------|
| tech | Resume + Interview + Tech Review |
| non-tech | Resume + Interview |

---

## 4. Orchestrator 职责边界

Orchestrator 是纯调度层，**不做任何数据加工**：

| 做的 | 不做的 |
|------|--------|
| 校验输入（非空、非乱码） | ❌ 不解析简历文本 |
| 按岗位类型决定启用哪些 Agent | ❌ 不提取结构化信息 |
| 管理并发（goroutine + errgroup） | ❌ 不调用 LLM |
| 收集 Agent 结果，传给 Decision Agent | ❌ 不评分、不判断、不分析 |
| 处理异常（单个失败不阻塞整体） | ❌ 不做任何"看"和"想"的工作 |

**Orchestrator 只管"传"和"汇"，"看"和"想"全部由 Agent 完成。**

---

## 5. 数据流

```
JobDescription + [Candidate{A, B, C}]
    │
    │  候选人之间并行
    │
    ├── CandidateA ── ResumeAgent ── 结构化简历 ──┬── InterviewAgent ────┐
    │                           + 作品集链接 ────┼── TechReviewAgent ────┤
    │                                            │                       │
    ├── CandidateB ── ResumeAgent ── 结构化简历 ──┬── InterviewAgent ────┤
    │                           + 作品集链接 ────┼── TechReviewAgent ────┤
    │                                            │                       │
    └── CandidateC ── ResumeAgent ── 结构化简历 ──┬── InterviewAgent ────┤
                                + 作品集链接 ────┼── TechReviewAgent ────┘
                                                                  │
                                                       所有评估结果
                                                                  │
                                                                  ▼
                                                          DecisionAgent
                                                                  │
                                                                  ▼
                                                              Report
```

- **Resume Agent 先跑**：产出结构化简历（技能、项目经历、疑点、亮点），供两个下游 Agent 复用
- **Interview + Tech Review 并行**：Resume 完成后，两者并行。Interview 用结构化简历出题；Tech Review 用结构化简历 + 作品集链接做交叉验证（简历声称 vs 实际代码）
- **作品集链接**：Orchestrator 和结构化简历一起传给 Tech Review，不经过 Resume Agent
- **Decision Agent 最后**：汇总所有评估，做横向对比和排名

---

## 6. 项目代码结构

```
muilAgent/
├── cmd/
│   └── server/
│       └── main.go              # 入口：启动 HTTP 服务
├── internal/
│   ├── agent/
│   │   ├── agent.go             # Agent 接口定义
│   │   ├── resume.go            # Resume Agent 实现
│   │   ├── interview.go         # Interview Agent 实现
│   │   ├── techreview.go        # Tech Review Agent（可选启用）
│   │   └── decision.go          # Decision Agent 实现
│   ├── orchestrator/
│   │   └── orchestrator.go      # 调度中心：并发控制、结果收集
│   ├── llm/
│   │   ├── client.go            # LLM HTTP 客户端（OpenAI 兼容）
│   │   ├── prompt.go            # Prompt 加载与管理
│   │   └── prompts/
│   │       ├── resume_system.txt
│   │       ├── interview_system.txt
│   │       ├── techreview_system.txt
│   │       └── decision_system.txt
│   ├── model/
│   │   ├── candidate.go         # 岗位、候选人、简历 数据模型
│   │   ├── assessment.go        # 各 Agent 评估结果模型
│   │   └── report.go            # 最终报告模型
│   ├── api/
│   │   ├── handler.go           # HTTP 接口处理
│   │   └── router.go            # 路由注册
│   └── config/
│       └── config.go            # 配置（API Key、模型选择、超时等）
├── docs/
│   └── superpowers/
│       └── specs/
│           └── 2026-06-30-recruitment-evaluation-system-design.md
├── go.mod
└── go.sum
```

---

## 7. API 设计

### 7.1 提交评估任务

```
POST /api/v1/evaluate
Content-Type: application/json
```

**请求体：**

```json
{
  "job": {
    "title": "后端开发工程师",
    "type": "tech",
    "description": "负责核心API设计与实现，要求5年以上Go经验..."
  },
  "candidates": [
    {
      "name": "张三",
      "resume_text": "张三，10年工作经验...",
      "portfolio_urls": ["https://github.com/zhangsan/project"]
    }
  ]
}
```

**响应体：** 同步返回完整评估报告（结构见附录）。V1 为同步模式，候选人少于 10 个时足够；未来可扩展异步轮询模式。

---

## 8. 技术选型

| 组件 | 选择 | 理由 |
|------|------|------|
| 语言 | Go 1.26 | 用户偏好，并发能力适合 Agent 并行 |
| LLM 调用 | 直接 HTTP（OpenAI 兼容 API） | 不引入 Agent 框架，轻量可控 |
| HTTP 框架 | `net/http` + 轻量路由 | 标准库优先，不引入重框架 |
| 并发控制 | `golang.org/x/sync/errgroup` | 标准并发工具，简洁可靠 |
| JSON | `encoding/json` | 标准库够用 |
| 配置 | 环境变量 + 配置文件 | 标准 Go 实践 |

**不依赖：** langchaingo、LangChain、AutoGen 等任何 Agent 框架。

---

## 9. 错误处理

### 9.1 LLM 调用层

| 错误类型 | 处理策略 |
|----------|----------|
| 网络超时 | 重试 3 次（指数退避），最终失败标记候选人为 "评估失败" |
| API 限流 | 等待后重试，超过上限标记候选人为 "评估失败" |
| 返回 JSON 格式不符 | 重试 1 次（调整 prompt 要求重新格式化），仍失败则记录原始返回并报错 |
| Token 超限 | 截断简历文本，记录警告日志 |

### 9.2 Agent 层

| 场景 | 处理 |
|------|------|
| 输入无效（空简历/乱码） | 返回明确错误信息，不传给 LLM |
| LLM 返回解析失败 | 记录原始 LLM 返回内容，便于调试 |
| 无评估材料（如无作品集） | 返回 "无可评估材料" 标记，非错误 |

### 9.3 Orchestrator 层

| 场景 | 处理 |
|------|------|
| 单个候选人评估失败 | 不阻塞其他候选人，报告中标记该候选人为 "评估失败" |
| 全部候选人失败 | 返回整体失败状态，附带所有详细错误信息 |
| Decision Agent 失败 | 降级：不生成综合报告，直接返回各候选人原始评估结果 |

---

## 10. 测试策略

| 测试层 | 测什么 | 怎么测 |
|--------|--------|--------|
| 单元测试 | Agent 输入校验、输出 JSON 解析、Prompt 构建 | 纯逻辑，不调 LLM |
| 集成测试 | Orchestrator 调度逻辑、并发正确性、错误隔离 | Mock LLM Client，注入预设返回 |
| LLM 回归测试 | Prompt 变更后输出格式是否仍然正确 | 录制的 LLM 返回 fixture 回放 |
| 端到端 | 完整流程能否跑通 | 真实 API Key，少量简历，人工检查报告质量 |

**核心原则：CI 不依赖真实 LLM 调用。** LLM 返回用 fixture 文件录制，CI 中回放验证。

---

## 11. 不做的（YAGNI）

- ❌ 不做异步任务队列（V1 同步足够）
- ❌ 不做 Agent 间直接通信（由 Orchestrator 集中协调）
- ❌ 不做 Prompt 动态生成（V1 用固定模板，改 Prompt 直接改文件）
- ❌ 不做 ReAct/Plan-Execute 模式（评估任务是一次性分析，不需要工具调用循环）
- ❌ 不做数据库持久化（V1 无状态服务，评估结果直接返回）
- ❌ 不做用户认证/权限

---

## 附录：最终输出报告结构

```json
{
  "job_title": "后端开发工程师",
  "job_type": "tech",
  "rankings": [
    {
      "rank": 1,
      "name": "张三",
      "scores": {
        "resume_match": 85,
        "tech_depth": "深度可信",
        "overall": 88
      },
      "tier": "first",
      "strengths": ["5年后端经验", "主导过千万级QPS系统重构"],
      "risks": ["最近半年经历空白，需面试确认原因"],
      "interview_focus": ["系统设计能力", "团队协作冲突处理"],
      "custom_questions": [
        {
          "category": "技术架构",
          "question": "你提到千万QPS重构，流量高峰时缓存击穿怎么处理的？"
        }
      ]
    }
  ],
  "recommendation": {
    "first_tier": ["张三"],
    "second_tier": ["李四", "赵六"],
    "third_tier": ["王五", "孙七"],
    "summary": "建议优先面试第一梯队候选人"
  }
}
```
