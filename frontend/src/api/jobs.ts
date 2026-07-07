import http from './http'
import type { Job, JobType, Report } from '../types'

export interface CreateJobPayload {
  title: string
  type: JobType
  description: string
  requirements?: string
  responsibilities?: string
}

export function createJob(payload: CreateJobPayload) {
  return http.post<Job>('/jobs', payload).then((res) => res.data)
}

export function listJobs() {
  return http.get<Job[]>('/jobs').then((res) => res.data)
}

export function getJob(jobId: string) {
  return http.get<Job>(`/jobs/${jobId}`).then((res) => res.data)
}

export function getReport(jobId: string) {
  return http.get<Report>(`/jobs/${jobId}/report`).then((res) => res.data)
}

export function triggerDecision(jobId: string) {
  return http.post<Report>(`/jobs/${jobId}/decide`, null, { timeout: 180000 }).then((res) => res.data)
}
