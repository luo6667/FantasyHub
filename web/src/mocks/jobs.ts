import type { SyncStatus } from '../types/system'
import { emitMockEvent } from './events'
import { bookmarks } from './seed-bookmarks'
import { documents } from './seed-knowledge'
import { timestamp } from './utils'

const jobs = new Set<string>()
let lastSyncedAt = timestamp(-7_200_000)
let prSyncedAt = lastSyncedAt

export function markPrSynced() {
  prSyncedAt = timestamp()
}

export function needsPrSync() {
  return Date.now() - Date.parse(prSyncedAt) >= 15 * 60_000
}

export function syncStatus(): SyncStatus {
  const ready = bookmarks.filter(({ enrich_status }) => enrich_status === 'ready').length +
    documents.filter(({ status }) => status === 'ready').length + Number(!needsPrSync())
  const percent = Math.round(100 * ready / (bookmarks.length + documents.length + 1))
  const minutes = Math.floor((Date.now() - Date.parse(lastSyncedAt)) / 60_000)
  return {
    percent,
    state: jobs.size ? 'syncing' : percent === 100 ? 'synced' : 'partial',
    active_jobs: jobs.size,
    last_synced_at: lastSyncedAt,
    last_synced_human: minutes < 1 ? '刚刚' : minutes < 60 ? `${minutes}分钟前` : `${Math.floor(minutes / 60)}小时前`,
  }
}

function emitStatus() {
  const { percent, state, active_jobs } = syncStatus()
  emitMockEvent('sync.status', { percent, state, active_jobs })
}

export function queueJob(key: string, duration: number, complete: () => void | Promise<void>, onQueued?: () => void) {
  if (jobs.has(key)) return false
  jobs.add(key)
  onQueued?.()
  emitStatus()
  setTimeout(async () => {
    try {
      await complete()
      lastSyncedAt = timestamp()
    } finally {
      jobs.delete(key)
      emitStatus()
    }
  }, duration)
  return true
}
