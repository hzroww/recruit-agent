# recruit-agent

[![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?style=flat&logo=go)](https://go.dev/)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

基于多 Agent 协同的智能招聘评估系统——提交岗位描述和候选人简历，自动生成可指导面试决策的综合评估报告。

## 核心设计

真实招聘中 HR、面试官、技术评审各司其职，**recruit-agent** 用多个 LLM Agent 模拟这个过程：

```
你的岗位 JD + 一堆简历
        │
        ▼
  ┌─────────────┐
  │ Orchestrator │  ← 纯调度，不做任何判断
  └──────┬──────┘
         │  候选人之间并行
         ▼
     Resume Agent（先跑）
     结构化提取 + 岗位匹配
         │
    ┌────┴────┐
    ▼         ▼
 Interview  Tech Review
 Agent      Agent（技术岗启用）
    │         │
    └────┬────┘
         ▼
   Decision Agent
   横向对比 + 排名 + 面试建议
         │
         ▼
    📊 综合评估报告
```

### 四个 Agent

| Agent | 做什么 | 输出 |
|-------|--------|------|
| **Resume** | 解析简历，提取结构化信息，与 JD 做匹配评分 | 技能/经验/匹配分/疑点 |
| **Interview** | 基于简历分析结果定制面试问题 | 分级的面试题 + 评分维度 |
| **Tech Review** | 交叉验证简历声称 vs 实际代码/项目（技术岗可选） | 技术深度评级 + 真实性分析 |
| **Decision** | 跨候选人横向对比，生成排名和决策建议 | 排名表 + 三梯队推荐 |

## 快速开始

### 前置要求

- Go 1.22+
- LLM API Key（兼容 OpenAI 协议，支持 DeepSeek / OpenAI 等）

### 安装与运行

```bash
git clone https://github.com/hzroww/recruit-agent.git
cd recruit-agent
go build ./...
```

### 配置

```bash
export LLM_API_KEY="your-api-key"           # 必填
export LLM_BASE_URL="https://api.deepseek.com"  # 可选，默认 DeepSeek
export LLM_MODEL="deepseek-chat"            # 可选
export PORT="8080"                          # 可选
```

### 启动

```bash
go run main.go
# 2026/07/02 16:00:00 启动招聘评估服务，端口 8080...
```

### 提交评估

```bash
curl -X POST http://localhost:8080/api/v1/evaluate \
  -H "Content-Type: application/json" \
  -d '{
    "job": {
      "title": "后端开发工程师",
      "type": "tech",
      "description": "负责核心API设计与实现，要求5年以上Go经验..."
    },
    "candidates": [
      {
        "name": "张三",
        "resume_text": "张三，10年工作经验...",
        "portfolio_texts": ["GitHub项目：微服务框架，2000+ star..."]
      }
    ]
  }'
```

### 响应

```json
{
  "job_title": "后端开发工程师",
  "job_type": "tech",
  "rankings": [
    {
      "rank": 1,
      "name": "张三",
      "scores": { "resume_match": 85, "tech_depth": "深度", "overall": 88 },
      "tier": "first",
      "strengths": ["5年Go经验", "主导过千万级QPS系统重构"],
      "risks": ["经历空白期，需面试确认"],
      "custom_questions": [
        { "category": "系统设计", "question": "流量高峰时缓存击穿怎么处理？" }
      ]
    }
  ],
  "recommendation": {
    "first_tier": ["张三"],
    "second_tier": [],
    "third_tier": [],
    "summary": "建议优先面试第一梯队候选人"
  }
}
```

## 架构

```
muilAgent/
├── main.go                    # 真实后端入口（多 Agent 评估服务）
├── internal/
│   ├── agent/                 # Agent 接口 + 4 个 Agent 实现
│   ├── orchestrator/          # 并发调度（goroutine + errgroup）
│   ├── llm/                   # LLM 客户端（OpenAI 兼容）+ Mock + Prompt
│   ├── model/                 # 数据模型
│   ├── api/                   # HTTP 接口
│   └── config/                # 环境变量配置
├── cmd/mockserver/            # 前端联调用的 mock 后端（登录/岗位/简历上传，写死假数据）
├── frontend/                  # Vue3 + Element Plus 前端（登录、岗位管理、简历上传与评估展示）
├── testdata/                  # 测试数据
└── docs/
    ├── api/                   # 接口契约文档（当前对齐 mock 后端）
    └── superpowers/           # 设计文档
        ├── specs/             # 需求规范
        └── plans/             # 实现计划
```

## 前端 Demo（Mock 后端）

`frontend/` 是一个可独立运行的简易前端，覆盖登录注册、创建岗位、上传简历（PDF/Word）、查看评估结果与梯队排名的完整流程。目前配合 `cmd/mockserver`（内存态、写死假评估数据）联调，尚未接入上方描述的真实多 Agent 管道——接口契约见 [docs/api/api-contract.md](docs/api/api-contract.md)，前端使用说明见 [frontend/README.md](frontend/README.md)。

```bash
# 终端 1：mock 后端（默认 :8080）
go run ./cmd/mockserver

# 终端 2：前端开发服务器（默认 :5173，已通过 vite proxy 转发 /api 到 mock 后端）
cd frontend
npm install
npm run dev
```

打开 http://localhost:5173 即可注册账号、创建岗位、上传简历并查看假评估结果。

## 技术选型

| 组件 | 选择 |
|------|------|
| 语言 | Go 1.26 |
| LLM 调用 | 直接 HTTP（OpenAI 兼容协议） |
| HTTP | `net/http` 标准库 |
| 并发 | `golang.org/x/sync/errgroup` |
| Agent 框架 | **不用** — 保持轻量可控 |

## 测试

```bash
go test ./... -race
```

所有 Agent 测试使用 Mock LLM 客户端，CI 不依赖真实 API 调用。

## 设计文档

- [系统设计规范](docs/superpowers/specs/2026-06-30-recruitment-evaluation-system-design.md)
- [实现计划](docs/superpowers/plans/2026-07-02-recruitment-evaluation-system-plan.md)

## License

MIT
