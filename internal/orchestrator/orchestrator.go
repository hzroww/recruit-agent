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

// Orchestrator coordinates the four agents to evaluate multiple candidates
// concurrently and produce a ranked report.
type Orchestrator struct {
	resumeAgent     agent.Agent
	interviewAgent  agent.Agent
	techReviewAgent agent.Agent // optional; only invoked for tech jobs
	decisionAgent   agent.Agent
}

// New constructs an Orchestrator with the four required agents.
// techReviewAgent may be nil when tech review is never needed, but in
// practice all four agents are always wired in — the orchestrator itself
// decides whether to invoke TechReview based on job type.
func New(
	resumeAgent agent.Agent,
	interviewAgent agent.Agent,
	techReviewAgent agent.Agent,
	decisionAgent agent.Agent,
) *Orchestrator {
	return &Orchestrator{
		resumeAgent:     resumeAgent,
		interviewAgent:  interviewAgent,
		techReviewAgent: techReviewAgent,
		decisionAgent:   decisionAgent,
	}
}

// Run evaluates every candidate in the request and produces a Report.
//
// Execution model:
//  1. Candidates run in parallel (outer errgroup).
//  2. Per candidate: Resume runs first, then Interview + TechReview run in
//     parallel (inner errgroup). TechReview only runs for tech jobs.
//  3. A single candidate failure does not cancel sibling evaluations.
//  4. After all candidates complete, the Decision Agent produces rankings.
//  5. If the Decision Agent fails, the orchestrator degrades gracefully by
//     returning an empty Report rather than an error.
//  6. If every single candidate fails, Run returns an error.
func (o *Orchestrator) Run(ctx context.Context, req *model.EvaluateRequest) (*model.Report, error) {
	isTech := req.Job.Type == model.JobTypeTech

	assessments := make([]*model.CandidateAssessment, len(req.Candidates))
	var mu sync.Mutex

	g, gCtx := errgroup.WithContext(ctx)
	for i := range req.Candidates {
		i := i // capture loop variable
		g.Go(func() error {
			assessment := o.evaluateCandidate(gCtx, &req.Job, &req.Candidates[i], isTech, nil)
			mu.Lock()
			assessments[i] = assessment
			mu.Unlock()
			return nil // single failure does not cancel siblings
		})
	}

	// Wait for all candidates to finish.
	if err := g.Wait(); err != nil {
		return nil, fmt.Errorf("candidate evaluation: %w", err)
	}

	// If every candidate produced no usable result, treat as a hard failure.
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

	return o.makeDecision(ctx, req.Job, assessments)
}

// EvaluateSingle evaluates a single candidate without running the Decision Agent.
// This is used for async per-candidate evaluation — the caller stores the
// returned CandidateAssessment and aggregates rankings later.
func (o *Orchestrator) EvaluateSingle(
	ctx context.Context, job *model.Job, candidate *model.Candidate,
	dimensions []model.ScoringDimension,
) *model.CandidateAssessment {
	return o.evaluateCandidate(ctx, job, candidate, job.Type == model.JobTypeTech, dimensions)
}

// evaluateCandidate runs the per-candidate pipeline.
func (o *Orchestrator) evaluateCandidate(
	ctx context.Context, job *model.Job, candidate *model.Candidate,
	isTech bool, dimensions []model.ScoringDimension,
) *model.CandidateAssessment {
	assessment := &model.CandidateAssessment{CandidateName: candidate.Name}

	// ---------- step 1: Resume Agent (must finish first) ----------
	resumeInput := &agent.AgentInput{
		JobDescription: job.Description,
		ResumeText:     candidate.ResumeText,
		Dimensions:     dimensions,
	}
	resumeOut, err := o.resumeAgent.Evaluate(ctx, resumeInput)
	if err != nil {
		log.Printf("[%s] Resume Agent error: %v", candidate.Name, err)
		assessment.Errors = append(assessment.Errors, fmt.Sprintf("resume: %v", err))
		return assessment
	}
	assessment.Resume = resumeOut.Resume

	// ---------- step 2: Interview + TechReview in parallel ----------
	eg, egCtx := errgroup.WithContext(ctx)

	var interviewErr, techErr error

	eg.Go(func() error {
		interviewInput := &agent.AgentInput{
			JobDescription:   job.Description,
			StructuredResume: resumeOut.Resume,
		}
		out, err := o.interviewAgent.Evaluate(egCtx, interviewInput)
		if err != nil {
			log.Printf("[%s] Interview Agent error: %v", candidate.Name, err)
			interviewErr = err
			return nil // do not cancel sibling
		}
		assessment.Interview = out.Interview
		return nil
	})

	// Tech Review only runs for tech job types.
	if isTech {
		eg.Go(func() error {
			techInput := &agent.AgentInput{
				JobDescription:   job.Description,
				StructuredResume: resumeOut.Resume,
				PortfolioTexts:   candidate.PortfolioTexts,
			}
			out, err := o.techReviewAgent.Evaluate(egCtx, techInput)
			if err != nil {
				log.Printf("[%s] Tech Review Agent error: %v", candidate.Name, err)
				techErr = err
				return nil
			}
			assessment.TechReview = out.TechReview
			return nil
		})
	}

	eg.Wait()

	// Merge errors after both goroutines complete (avoids data race).
	if interviewErr != nil {
		assessment.Errors = append(assessment.Errors, "interview: "+interviewErr.Error())
	}
	if techErr != nil {
		assessment.Errors = append(assessment.Errors, "tech_review: "+techErr.Error())
	}

	return assessment
}

// MakeDecision calls the Decision Agent to produce final rankings and tiers
// for a set of already-evaluated candidates. Unlike the private makeDecision
// helper used by Run, this is invoked on-demand (e.g. via a "决策" button)
// once all candidates in a job have completed their per-candidate evaluation.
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
		Job        model.Job                    `json:"job"`
		Dimensions []model.ScoringDimension      `json:"dimensions,omitempty"`
		Candidates []*model.CandidateAssessment  `json:"candidates"`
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

// makeDecision calls the Decision Agent. If it fails, we degrade gracefully
// by returning an empty Report rather than aborting the whole pipeline.
func (o *Orchestrator) makeDecision(
	ctx context.Context, job model.Job, assessments []*model.CandidateAssessment,
) (*model.Report, error) {
	allJSON, err := json.MarshalIndent(assessments, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal assessments: %w", err)
	}

	// The DecisionAgent reuses ResumeText to carry the aggregated assessments.
	decisionInput := &agent.AgentInput{
		JobDescription: job.Description,
		ResumeText:     string(allJSON),
	}

	out, err := o.decisionAgent.Evaluate(ctx, decisionInput)
	if err != nil {
		// Degrade gracefully — return an empty report.
		log.Printf("Decision Agent failed: %v, returning empty report", err)
		return &model.Report{
			JobTitle: job.Title,
			JobType:  job.Type,
		}, nil
	}

	if out.Report == nil {
		return &model.Report{
			JobTitle: job.Title,
			JobType:  job.Type,
		}, nil
	}

	out.Report.JobTitle = job.Title
	out.Report.JobType = job.Type
	return out.Report, nil
}
