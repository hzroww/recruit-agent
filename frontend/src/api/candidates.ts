import http from './http'
import type { Candidate } from '../types'

export function uploadCandidate(jobId: string, resumeText: string, name?: string): Promise<Candidate> {
  return http
    .post<Candidate>(`/jobs/${jobId}/candidates`, {
      name: name || '',
      resume_text: resumeText,
    })
    .then((res) => res.data)
}

export function listCandidates(jobId: string) {
  return http.get<Candidate[]>(`/jobs/${jobId}/candidates`).then((res) => res.data)
}

export function getCandidate(jobId: string, candidateId: string) {
  return http.get<Candidate>(`/jobs/${jobId}/candidates/${candidateId}`).then((res) => res.data)
}

export function deleteCandidate(jobId: string, candidateId: string) {
  return http.delete(`/jobs/${jobId}/candidates/${candidateId}`).then((res) => res.data)
}
