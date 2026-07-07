package main

import (
	"log"
	"net/http"
	"os"

	"muilAgent/internal/agent"
	"muilAgent/internal/config"
	"muilAgent/internal/llm"
	"muilAgent/internal/orchestrator"
	"muilAgent/backend/internal/api"
	"muilAgent/backend/internal/db"
)

func main() {
	// 1. 加载配置
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	// 2. 连接 MySQL
	database, err := db.NewMySQL(cfg)
	if err != nil {
		log.Fatalf("connect mysql: %v", err)
	}
	log.Println("MySQL connected")

	// 3. 创建 LLM 客户端
	llmClient := llm.NewOpenAIClient(cfg)

	// 4. 创建 Agent 实例
	resumeAgent := agent.NewResumeAgent(llmClient)
	interviewAgent := agent.NewInterviewAgent(llmClient)
	techReviewAgent := agent.NewTechReviewAgent(llmClient)
	decisionAgent := agent.NewDecisionAgent(llmClient)
	jdAnalysisAgent := agent.NewJDAnalysisAgent(llmClient)

	// 5. 创建 Orchestrator
	orch := orchestrator.New(resumeAgent, interviewAgent, techReviewAgent, decisionAgent)

	// 6. 创建路由
	router := api.NewRouter(database, orch, jdAnalysisAgent)

	// 7. 启动服务
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("Starting recruitment evaluation service on port %s...", port)
	if err := http.ListenAndServe(":"+port, router); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
