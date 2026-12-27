import type { EnrichStatus } from './bookmarks'
import type { AnswerReview, Citation, DocStatus } from './knowledge'
import type { PrFeedbackReason } from './prs'
import type { SyncStatus } from './system'

type EventUnion<Payloads, Extra = object> = {
  [Name in keyof Payloads]: { type: Name; data: Payloads[Name] } & Extra
}[keyof Payloads]

export interface ChatEvents {
  citations: { message_id: string; citations: Citation[] }
  delta: { text: string }
  done: { message_id: string; latency_ms: number; review_status: 'pending' }
  error: { code: number; msg: string }
}

export type ChatEvent = EventUnion<ChatEvents>

export interface RealtimeEvents {
  'sync.status': Pick<SyncStatus, 'percent' | 'state' | 'active_jobs'>
  'bookmark.ready': { bookmark_id: string; status: Extract<EnrichStatus, 'ready' | 'failed'> }
  'kb.doc.status': { doc_id: string; status: DocStatus; chunk_count: number }
  'kb.review.ready': { conversation_id: string; message_id: string; review_result: AnswerReview }
  'review.cards.ready': { doc_id: string }
  'report.failed': { issue_key: string }
  'report.ready': { issue_key: string; status: 'ready' }
  'pr.feedback': { pr_id: string; repo: string; title: string; reason: PrFeedbackReason }
  'review.due': { due_count: number }
}

export type RealtimeEvent = EventUnion<RealtimeEvents, { ts: string }>
