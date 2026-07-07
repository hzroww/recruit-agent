// 与 docs/api/api-contract.md 保持一致的类型定义。

export type JobType = 'tech' | 'non-tech'

export interface User {
  id: string
  username: string
  name: string
}

export interface AuthResponse {
  token: string
  user: User
}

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

export interface ExperienceItem {
  title: string
  company: string
  duration: string
  highlights: string[]
}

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

export interface Question {
  category: string
  question: string
}

export interface InterviewResult {
  tech_questions: Question[]
  behavior_questions: Question[]
  score_dimensions: string[]
}

export interface TechReviewResult {
  tech_stack_match?: string
  code_quality?: string
  consistency_analysis?: string
  depth_rating?: string
  no_material: boolean
}

export interface CandidateAssessment {
  candidate_name: string
  resume?: ResumeResult
  interview?: InterviewResult
  tech_review?: TechReviewResult
  decision?: DecisionResult
  errors?: string[]
}

// 目前 mock 后端恒为 "completed"；真实后端接入异步分析后可能出现 "analyzing" / "failed"。
export type CandidateStatus = 'completed' | 'analyzing' | 'failed' | string

export type Tier = 'first' | 'second' | 'third' | 'pending' | string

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

export interface ScoreBreakdown {
  resume_match: number
  dimension_scores: DimensionScore[]
  tech_depth?: string
  overall: number
}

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

export interface Recommendation {
  first_tier: string[]
  second_tier: string[]
  third_tier: string[]
  summary: string
}

export interface Report {
  job_title: string
  job_type: JobType
  decision_pending: boolean
  rankings: Ranking[]
  recommendation: Recommendation
}
