export const purposes = ['learn', 'use', 'reference', 'interview', 'inspire', 'tool'] as const
export type Purpose = typeof purposes[number]
export type BookmarkSource = 'web' | 'extension' | 'report'
export type EnrichStatus = 'pending' | 'running' | 'ready' | 'failed'

export interface Bookmark {
  id: string
  url: string
  title: string
  domain: string
  purpose: Purpose
  ai_suggested_purpose: Purpose | null
  summary: string
  scrape_status: 'pending' | 'success' | 'degraded' | 'failed'
  enrich_status: EnrichStatus
  tags: string[]
  badges: { lang?: string; stars?: string }[]
  source: BookmarkSource
  error_msg: string
  created_at: string
  updated_at: string
}

export interface BookmarkQuery {
  purpose?: Purpose
  q?: string
  sort?: 'updated_at'
  limit_per_group?: number
}

export interface CreateBookmark {
  url: string
  title?: string
  purpose?: Purpose
  source?: BookmarkSource
  selected_text?: string
}

export type EditBookmark = Partial<Pick<Bookmark, 'title' | 'purpose' | 'tags'>>

export interface BookmarkGroups {
  stats: {
    group_count: number
    total: number
    week_new: number
    ai_summarized_pct: number
  }
  groups: { purpose: Purpose; count: number; ai_summary: string; items: Bookmark[] }[]
}

export interface BookmarkDigest {
  digest_date: string
  content: string
  highlights: string[]
}
