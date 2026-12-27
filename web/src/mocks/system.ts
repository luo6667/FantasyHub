import type { CatchUpResult, GlobalSearch } from '../types/system'
import { emitMockEvent } from './events'
import { needsPrSync, syncStatus } from './jobs'
import { enqueuePrSync } from './prs'
import { enqueueReport, hasCurrentReport } from './reports'
import { dueReviewCount } from './reviews'
import { bookmarks } from './seed-bookmarks'
import { documents } from './seed-knowledge'
import { prs } from './seed-prs'
import { matches } from './utils'

let lastReminderDate = ''

export const systemHandlers = {
  syncStatus,
  catchUp(): CatchUpResult {
    const triggered: CatchUpResult['triggered'] = []
    if (needsPrSync() && enqueuePrSync()) triggered.push('pr.sync')
    if (!hasCurrentReport() && enqueueReport()) triggered.push('report.weekly')

    const due_review_count = dueReviewCount()
    const today = new Date().toDateString()
    if (due_review_count > 0 && lastReminderDate !== today) {
      lastReminderDate = today
      emitMockEvent('review.due', { due_count: due_review_count })
    }
    return { triggered, due_review_count }
  },
  search({ q }: { q: string }): GlobalSearch {
    if (!q.trim()) return { bookmarks: [], documents: [], prs: [] }
    return {
      bookmarks: bookmarks.filter((item) => matches(q, item.title, item.url, ...item.tags)).slice(0, 8)
        .map(({ id, title, url }) => ({ id, title, url })),
      documents: documents.filter((item) => matches(q, item.title)).slice(0, 8)
        .map(({ id, title, source_type }) => ({ id, title, source_type })),
      prs: prs.filter((item) => matches(q, item.title, item.repo_full_name, item.author, String(item.pr_number), '#' + item.pr_number)).slice(0, 8)
        .map(({ id, title, repo_full_name, url }) => ({ id, title, repo_full_name, url })),
    }
  },
}
