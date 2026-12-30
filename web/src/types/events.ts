import type { EnrichStatus } from './bookmarks'
import type { PrFeedbackReason } from './prs'
import type { SyncStatus } from './system'

type EventUnion<Payloads, Extra = object> = {
  [Name in keyof Payloads]: { type: Name; data: Payloads[Name] } & Extra
}[keyof Payloads]

export interface RealtimeEvents {
  'sync.status': Pick<SyncStatus, 'percent' | 'state' | 'active_jobs'>
  'bookmark.ready': { bookmark_id: string; status: Extract<EnrichStatus, 'ready' | 'failed'> }
  'review.source.status': { doc_id: string }
  'report.failed': { issue_key: string }
  'report.ready': { issue_key: string; status: 'ready' }
  'pr.feedback': { pr_id: string; repo: string; title: string; reason: PrFeedbackReason }
  'review.due': { due_count: number }
}

export type RealtimeEvent = EventUnion<RealtimeEvents, { ts: string }>
