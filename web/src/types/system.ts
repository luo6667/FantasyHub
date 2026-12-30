export type SyncState = 'syncing' | 'synced' | 'partial' | 'error'

export interface SyncStatus {
  percent: number
  state: SyncState
  last_synced_at: string | null
  last_synced_human: string
  active_jobs: number
}

export interface CatchUpResult {
  triggered: 'report.weekly'[]
  due_review_count: number
}

export interface GlobalSearch {
  bookmarks: { id: string; title: string; url: string }[]
  documents: { id: string; title: string; source_type: 'markdown' | 'pdf' }[]
}

export interface QueuedJob {
  status: 'queued'
}
