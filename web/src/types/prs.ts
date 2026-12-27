export const prFilters = ['all', 'pending_review', 'has_feedback', 'ci_failed', 'merged'] as const
export type PrFilter = typeof prFilters[number]
export type CiStatus = 'passed' | 'failed' | 'pending' | 'unknown'
export type PrFeedbackReason = 'changes_requested' | 'commented' | 'ci_failed' | 'approved' | 'merged' | 'closed'

export interface PrQuery {
  filter?: PrFilter
  q?: string
  sort?: 'updated_at'
}

export interface PullRequest {
  id: string
  repo_full_name: string
  pr_number: number
  title: string
  url: string
  state: 'open' | 'closed' | 'merged'
  author: string
  base_branch: string
  head_branch: string
  ci_status: CiStatus
  ci_passed_count: number
  ci_total_count: number
  has_new_feedback: boolean
  review_state: 'pending' | 'approved' | 'changes_requested' | 'commented'
  comment_count: number
  labels: string[]
  last_feedback_by: string
  last_feedback_summary: string
  last_feedback_at: string | null
  github_updated_at: string
  synced_at: string
}

export interface PrOverview {
  total: number
  pending_count: number
  merged_count: number
  ci_pass_rate: number
  ci_distribution: Record<CiStatus, number>
  feedback: PullRequest[]
  counts: Record<PrFilter, number>
  activity_trend: { date: string; opened: number; merged: number }[]
}
