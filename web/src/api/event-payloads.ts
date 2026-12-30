import type { RealtimeEvent } from '../types/events'
import { ApiError, isRecord } from './errors'

function numbers(value: Record<string, unknown>, ...keys: string[]) {
  return keys.every((key) => typeof value[key] === 'number' && Number.isFinite(value[key]))
}

function strings(value: Record<string, unknown>, ...keys: string[]) {
  return keys.every((key) => typeof value[key] === 'string')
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
    'review.source.status': () => strings(data, 'doc_id'),
    'report.failed': () => strings(data, 'issue_key'),
    'report.ready': () => strings(data, 'issue_key') && data.status === 'ready',
    'pr.feedback': () => strings(data, 'pr_id', 'repo', 'title', 'reason'),
    'review.due': () => numbers(data, 'due_count'),
  }
  if (!Object.hasOwn(valid, type)) return undefined
  if (!valid[type as keyof typeof valid]()) throw new ApiError(`WebSocket 事件 ${type} 的数据格式无效`)
  return value as RealtimeEvent
}
