package main

import (
	"log"
	"net/http"
	"os"

	"muilAgent/internal/agent"
	"muilAgent/internal/api"
	"muilAgent/internal/config"
	"muilAgent/internal/llm"
	"muilAgent/internal/orchestrator"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	// Create LLM client
	llmClient := llm.NewOpenAIClient(cfg)

	// Create Agent instances
	resumeAgent := agent.NewResumeAgent(llmClient)
	interviewAgent := agent.NewInterviewAgent(llmClient)
	techReviewAgent := agent.NewTechReviewAgent(llmClient)
	decisionAgent := agent.NewDecisionAgent(llmClient)

	// Create Orchestrator
	orch := orchestrator.New(resumeAgent, interviewAgent, techReviewAgent, decisionAgent)

	// Create router
	router := api.NewRouter(orch)

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("Starting recruitment evaluation service on port %s...", port)
	if err := http.ListenAndServe(":"+port, router); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
