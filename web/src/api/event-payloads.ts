import type { ChatEvent, RealtimeEvent } from '../types/events'
import { ApiError, isRecord } from './errors'

function numbers(value: Record<string, unknown>, ...keys: string[]) {
  return keys.every((key) => typeof value[key] === 'number' && Number.isFinite(value[key]))
}

function strings(value: Record<string, unknown>, ...keys: string[]) {
  return keys.every((key) => typeof value[key] === 'string')
}

function isCitation(value: unknown) {
  return isRecord(value) &&
    strings(value, 'chunk_id', 'doc_id', 'doc_title', 'heading_path', 'snippet') &&
    numbers(value, 'num', 'score') && (value.page_no === null || numbers(value, 'page_no'))
}

function isAnswerReview(value: unknown) {
  return isRecord(value) && numbers(value, 'score', 'citation_total', 'citation_verified') &&
    ['pass', 'warning', 'fail'].some((entry) => entry === value.consistency) &&
    strings(value, 'summary') && Array.isArray(value.warnings) &&
    value.warnings.every((warning: unknown) => isRecord(warning) && strings(warning, 'claim', 'severity'))
}

export function parseChatEvent(type: string, rawData: string): ChatEvent | undefined {
  if (!['citations', 'delta', 'done', 'error'].includes(type)) return undefined
  let data: unknown
  try {
    data = JSON.parse(rawData)
  } catch {
    throw new ApiError(`SSE 事件 ${type} 的 JSON 无效`)
  }
  if (!isRecord(data)) throw new ApiError(`SSE 事件 ${type} 的数据格式无效`)

  const valid = {
    citations: () => strings(data, 'message_id') && Array.isArray(data.citations) && data.citations.every(isCitation),
    delta: () => strings(data, 'text'),
    done: () => strings(data, 'message_id') && numbers(data, 'latency_ms') && data.review_status === 'pending',
    error: () => numbers(data, 'code') && strings(data, 'msg'),
  }
  if (!valid[type as keyof typeof valid]()) throw new ApiError(`SSE 事件 ${type} 的数据格式无效`)
  return { type, data } as ChatEvent
}

export function parseRealtimeEvent(rawMessage: string): RealtimeEvent | undefined {
  const value: unknown = JSON.parse(rawMessage)
  if (!isRecord(value) || typeof value.type !== 'string' || typeof value.ts !== 'string' ||
      !Number.isFinite(Date.parse(value.ts)) || !isRecord(value.data)) {
    throw new ApiError('WebSocket 事件格式无效')
  }
  const { data, type } = value
  const valid = {
    'sync.status': () => numbers(data, 'percent', 'active_jobs') &&
      ['syncing', 'synced', 'partial', 'error'].some((state) => state === data.state),
    'bookmark.ready': () => strings(data, 'bookmark_id') && (data.status === 'ready' || data.status === 'failed'),
    'kb.doc.status': () => strings(data, 'doc_id') && numbers(data, 'chunk_count') &&
      ['pending', 'parsing', 'embedding', 'ready', 'failed'].some((state) => state === data.status),
    'kb.review.ready': () => strings(data, 'conversation_id', 'message_id') && isAnswerReview(data.review_result),
    'review.cards.ready': () => strings(data, 'doc_id'),
    'report.failed': () => strings(data, 'issue_key'),
    'report.ready': () => strings(data, 'issue_key') && data.status === 'ready',
    'pr.feedback': () => strings(data, 'pr_id', 'repo', 'title', 'reason'),
    'review.due': () => numbers(data, 'due_count'),
  }
  if (!Object.hasOwn(valid, type)) return undefined
  if (!valid[type as keyof typeof valid]()) throw new ApiError(`WebSocket 事件 ${type} 的数据格式无效`)
  return value as RealtimeEvent
}
