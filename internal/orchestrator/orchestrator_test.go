package orchestrator

import (
	"context"
	"testing"

	"muilAgent/internal/agent"
	"muilAgent/internal/llm"
	"muilAgent/internal/model"
)

// ---------- helpers ----------

func resumeJSON() string {
	return `{
		"skills": ["Go"],
		"experience": [],
		"education": "本科",
		"match_score": 80,
		"highlights": [],
		"concerns": [],
		"vague_points": []
	}`
}

func interviewJSON() string {
	return `{
		"tech_questions": [{"category": "Go", "question": "goroutine vs thread?"}],
		"behavior_questions": [],
		"score_dimensions": ["技术", "沟通"]
	}`
}

func techReviewJSON() string {
	return `{
		"tech_stack_match": "匹配",
		"code_quality": "良好",
		"consistency_analysis": "一致",
		"depth_rating": "熟练",
		"no_material": false
	}`
}

func decisionJSON() string {
	return `{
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
	}`
}

func makeOrch(resume, interview, tech, decision llm.LLMClient) *Orchestrator {
	return New(
		agent.NewResumeAgent(resume),
		agent.NewInterviewAgent(interview),
		agent.NewTechReviewAgent(tech),
		agent.NewDecisionAgent(decision),
	)
}

// ---------- tests ----------

func TestOrchestrator_RunSingleCandidate(t *testing.T) {
	orch := makeOrch(
		llm.NewMockClient([]string{resumeJSON()}),
		llm.NewMockClient([]string{interviewJSON()}),
		llm.NewMockClient([]string{techReviewJSON()}),
		llm.NewMockClient([]string{decisionJSON()}),
	)

	req := &model.EvaluateRequest{
		Job: model.Job{
			Title:       "后端开发",
			Type:        model.JobTypeTech,
			Description: "Go开发",
		},
		Candidates: []model.Candidate{
			{
				Name:           "张三",
				ResumeText:     "5年Go经验",
				PortfolioTexts: []string{"代码片段"},
			},
		},
	}

	report, err := orch.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if report == nil {
		t.Fatal("expected report, got nil")
	}
	if len(report.Rankings) != 1 {
		t.Fatalf("expected 1 ranking, got %d", len(report.Rankings))
	}
}

func TestOrchestrator_NonTechJobSkipsTechReview(t *testing.T) {
	// The resume agent and interview agent each get called once.
	// Tech review should NOT be called for a non-tech job.
	// Decision agent gets called once.
	orch := makeOrch(
		llm.NewMockClient([]string{resumeJSON()}),
		llm.NewMockClient([]string{interviewJSON()}),
		llm.NewMockClient([]string{}), // tech review should never be called
		llm.NewMockClient([]string{decisionJSON()}),
	)

	req := &model.EvaluateRequest{
		Job: model.Job{
			Title:       "运营经理",
			Type:        model.JobTypeNonTech,
			Description: "用户运营",
		},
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

func TestOrchestrator_MultipleCandidatesParallel(t *testing.T) {
	// Each candidate needs its own set of mock responses.
	// Candidate A: resume + interview + tech-review
	// Candidate B: resume + interview + tech-review
	// Decision: once
	orch := makeOrch(
		llm.NewMockClient([]string{resumeJSON(), resumeJSON()}),
		llm.NewMockClient([]string{interviewJSON(), interviewJSON()}),
		llm.NewMockClient([]string{techReviewJSON(), techReviewJSON()}),
		llm.NewMockClient([]string{decisionJSON()}),
	)

	req := &model.EvaluateRequest{
		Job: model.Job{
			Title:       "后端开发",
			Type:        model.JobTypeTech,
			Description: "Go开发",
		},
		Candidates: []model.Candidate{
			{Name: "张三", ResumeText: "5年Go经验", PortfolioTexts: []string{"代码片段"}},
			{Name: "李四", ResumeText: "3年Go经验", PortfolioTexts: []string{"项目链接"}},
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

func TestOrchestrator_DecisionAgentDegradesGracefully(t *testing.T) {
	orch := makeOrch(
		llm.NewMockClient([]string{resumeJSON()}),
		llm.NewMockClient([]string{interviewJSON()}),
		llm.NewMockClient([]string{techReviewJSON()}),
		llm.NewMockClient([]string{}), // Decision agent will fail (exhausted mock)
	)

	req := &model.EvaluateRequest{
		Job: model.Job{
			Title:       "后端开发",
			Type:        model.JobTypeTech,
			Description: "Go开发",
		},
		Candidates: []model.Candidate{
			{Name: "张三", ResumeText: "5年Go经验", PortfolioTexts: []string{"代码片段"}},
		},
	}

	report, err := orch.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("expected graceful degradation, got error: %v", err)
	}
	if report == nil {
		t.Fatal("expected non-nil report on degradation")
	}
}

func TestOrchestrator_AllCandidatesFail(t *testing.T) {
	// No mock responses → Resume Agent fails → assessment has nil Resume.
	orch := makeOrch(
		llm.NewMockClient([]string{}),
		llm.NewMockClient([]string{}),
		llm.NewMockClient([]string{}),
		llm.NewMockClient([]string{}),
	)

	req := &model.EvaluateRequest{
		Job: model.Job{
			Title:       "后端开发",
			Type:        model.JobTypeTech,
			Description: "Go开发",
		},
		Candidates: []model.Candidate{
			{Name: "张三", ResumeText: "5年Go经验"},
		},
	}

	_, err := orch.Run(context.Background(), req)
	if err == nil {
		t.Fatal("expected error when all candidates fail")
	}
}

func TestOrchestrator_PartialCandidateFailureDoesNotBlockOthers(t *testing.T) {
	// Candidate A (zhang): Resume fails (bad JSON → parse error)
	// Candidate B (li): Everything works
	orch := New(
		agent.NewResumeAgent(llm.NewMockClient([]string{
			`{"bad json`, // zhang resume fails to parse
			resumeJSON(), // li resume succeeds
		})),
		agent.NewInterviewAgent(llm.NewMockClient([]string{
			interviewJSON(), // li interview (zhang's interview is skipped because resume failed)
		})),
		agent.NewTechReviewAgent(llm.NewMockClient([]string{
			techReviewJSON(), // li tech review
		})),
		agent.NewDecisionAgent(llm.NewMockClient([]string{
			decisionJSON(),
		})),
	)

	req := &model.EvaluateRequest{
		Job: model.Job{
			Title:       "后端开发",
			Type:        model.JobTypeTech,
			Description: "Go开发",
		},
		Candidates: []model.Candidate{
			{Name: "张三", ResumeText: "5年Go经验", PortfolioTexts: []string{"代码片段"}},
			{Name: "李四", ResumeText: "3年Go经验", PortfolioTexts: []string{"项目链接"}},
		},
	}

	report, err := orch.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if report == nil {
		t.Fatal("expected report, got nil")
	}
	// We got a report, so at least one candidate succeeded.
}

func TestEvaluateSingle_Success(t *testing.T) {
	resumeResp := `{"skills":["Go"],"experience":[],"education":"本科","match_score":85,"highlights":[],"concerns":[],"vague_points":[]}`
	interviewResp := `{"tech_questions":[],"behavior_questions":[],"score_dimensions":[]}`
	techResp := `{"tech_stack_match":"匹配","code_quality":"好","consistency_analysis":"一致","depth_rating":"深度","no_material":false}`

	mock := llm.NewMockClient([]string{resumeResp, interviewResp, techResp})
	orch := New(
		agent.NewResumeAgent(mock),
		agent.NewInterviewAgent(mock),
		agent.NewTechReviewAgent(mock),
		agent.NewDecisionAgent(mock),
	)

	job := &model.Job{Title: "后端", Type: model.JobTypeTech, Description: "Go 工程师"}
	candidate := &model.Candidate{Name: "测试", ResumeText: "5年 Go 经验"}

	assessment := orch.EvaluateSingle(context.Background(), job, candidate, nil)

	if assessment.Resume == nil {
		t.Fatal("expected Resume result")
	}
	if assessment.Interview == nil {
		t.Fatal("expected Interview result")
	}
	if assessment.TechReview == nil {
		t.Fatal("expected TechReview result for tech job")
	}
	if assessment.Resume.MatchScore != 85 {
		t.Fatalf("expected match_score 85, got %v", assessment.Resume.MatchScore)
	}
}

func TestEvaluateSingle_NonTechSkipsReview(t *testing.T) {
	resumeResp := `{"skills":["运营"],"experience":[],"education":"本科","match_score":70,"highlights":[],"concerns":[],"vague_points":[]}`
	interviewResp := `{"tech_questions":[],"behavior_questions":[],"score_dimensions":[]}`

	mock := llm.NewMockClient([]string{resumeResp, interviewResp})
	orch := New(
		agent.NewResumeAgent(mock),
		agent.NewInterviewAgent(mock),
		agent.NewTechReviewAgent(mock),
		agent.NewDecisionAgent(mock),
	)

	job := &model.Job{Title: "运营", Type: model.JobTypeNonTech, Description: "运营专员"}
	candidate := &model.Candidate{Name: "测试", ResumeText: "3年运营经验"}

	assessment := orch.EvaluateSingle(context.Background(), job, candidate, nil)

	if assessment.TechReview != nil {
		t.Fatal("expected no TechReview for non-tech job")
	}
}

func TestOrchestrator_EmptyCandidates(t *testing.T) {
	orch := makeOrch(
		llm.NewMockClient([]string{}),
		llm.NewMockClient([]string{}),
		llm.NewMockClient([]string{}),
		llm.NewMockClient([]string{}),
	)

	req := &model.EvaluateRequest{
		Job: model.Job{
			Title:       "后端开发",
			Type:        model.JobTypeTech,
			Description: "Go开发",
		},
		Candidates: []model.Candidate{},
	}

	_, err := orch.Run(context.Background(), req)
	if err == nil {
		t.Fatal("expected error when no candidates provided")
	}
}
