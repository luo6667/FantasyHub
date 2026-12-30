import type { CatchUpResult, GlobalSearch } from '../types/system'
import { emitMockEvent } from './events'
import { syncStatus } from './jobs'
import { enqueueReport, hasCurrentReport } from './reports'
import { documents, dueReviewCount } from './reviews'
import { bookmarks } from './seed-bookmarks'
import { matches } from './utils'

let lastReminderDate = ''

export const systemHandlers = {
  syncStatus,
  catchUp(): CatchUpResult {
    const triggered: CatchUpResult['triggered'] = []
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
    if (!q.trim()) return { bookmarks: [], documents: [] }
    return {
      bookmarks: bookmarks.filter((item) => matches(q, item.title, item.url, ...item.tags)).slice(0, 8)
        .map(({ id, title, url }) => ({ id, title, url })),
      documents: documents.filter((item) => matches(q, item.title)).slice(0, 8)
        .map(({ doc_id, title, source_type }) => ({ id: doc_id, title, source_type })),
    }
  },
}
