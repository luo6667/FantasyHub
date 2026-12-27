import { prFilters } from '../types/prs'
import type { PrFilter, PrOverview, PrQuery, PullRequest } from '../types/prs'
import { emitMockEvent } from './events'
import { markPrSynced, queueJob } from './jobs'
import { prActivity, prs } from './seed-prs'
import { findItem, invalid, matches, timestamp } from './utils'

const filters: Record<PrFilter, (pr: PullRequest) => boolean> = {
  all: () => true,
  pending_review: (item) => item.state === 'open' && item.review_state === 'pending',
  has_feedback: (item) => item.has_new_feedback,
  ci_failed: (item) => item.ci_status === 'failed',
  merged: (item) => item.state === 'merged',
}

let sentDemoFeedback = false

export function enqueuePrSync() {
  return queueJob('pr.sync', 900, () => {
    const now = timestamp()
    markPrSynced()
    for (const item of prs) item.synced_at = now

    if (!sentDemoFeedback && prs.length > 4) {
      sentDemoFeedback = true
      const item = prs[4]
      item.has_new_feedback = true
      item.review_state = 'changes_requested'
      item.last_feedback_by = 'maintainer'
      item.last_feedback_summary = '请给浏览器定位逻辑补一个回归用例。'
      item.last_feedback_at = item.github_updated_at = now
      item.comment_count += 1
      emitMockEvent('pr.feedback', {
        pr_id: item.id, repo: item.repo_full_name, title: item.title, reason: 'changes_requested',
      })
    }
  })
}

export const prHandlers = {
  listPrs(query?: PrQuery | void) {
    const { filter = 'all', q } = query ?? {}
    if (!prFilters.includes(filter)) invalid('PR 筛选条件无效')
    return prs.filter((item) => filters[filter](item) && matches(q, item.title, item.repo_full_name, item.author, String(item.pr_number)))
      .sort((a, b) => b.github_updated_at.localeCompare(a.github_updated_at))
  },
  prOverview(): PrOverview {
    const ci_distribution = { passed: 0, failed: 0, pending: 0, unknown: 0 }
    for (const item of prs) ci_distribution[item.ci_status] += 1
    const completedChecks = ci_distribution.passed + ci_distribution.failed

    return {
      total: prs.length,
      pending_count: prs.filter((item) => item.state === 'open').length,
      merged_count: prs.filter(filters.merged).length,
      ci_pass_rate: completedChecks ? Math.round(100 * ci_distribution.passed / completedChecks) : 0,
      ci_distribution,
      feedback: prs.filter(filters.has_feedback),
      counts: {
        all: prs.length,
        pending_review: prs.filter(filters.pending_review).length,
        has_feedback: prs.filter(filters.has_feedback).length,
        ci_failed: ci_distribution.failed,
        merged: prs.filter(filters.merged).length,
      },
      activity_trend: prActivity(),
    }
  },
  syncPrs() {
    enqueuePrSync()
    return { status: 'queued' } as const
  },
  ackPr(id: string) {
    const item = findItem(prs, (pr) => pr.id === id, 'PR')
    item.has_new_feedback = false
    return item
  },
}
