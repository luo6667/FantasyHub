import { ApiError } from '../api/errors'
import { purposes } from '../types/bookmarks'
import type { Bookmark, BookmarkGroups, BookmarkQuery, CreateBookmark } from '../types/bookmarks'
import type { RestInput } from '../types/rest'
import { emitMockEvent } from './events'
import { queueJob } from './jobs'
import { bookmarks, groupSummaries } from './seed-bookmarks'
import { dayMs, findItem, invalid, matches, mockId, timestamp, webUrl } from './utils'

function bookmarkById(id: string) {
  return findItem(bookmarks, (item) => item.id === id, '收藏')
}

function queueEnrichment(item: Bookmark, selectedText = '', retry = false) {
  return queueJob(`bookmark:${item.id}`, 700, () => {
    if (!bookmarks.includes(item)) return
    item.scrape_status = selectedText ? 'success' : 'degraded'
    item.enrich_status = 'ready'
    item.ai_suggested_purpose = item.purpose
    const excerpt = selectedText.trim().slice(0, 180)
    const previous = item.summary.split('\n\n')[0]
    const summary = excerpt || previous || `来自 ${item.domain} 的链接，可以从原文继续阅读。`
    item.summary = retry && item.tags.length ? `${summary}\n\n关键词：${item.tags.join('、')}。` : summary
    item.updated_at = timestamp()
    emitMockEvent('bookmark.ready', { bookmark_id: item.id, status: 'ready' })
  }, () => {
    if (retry) item.enrich_status = 'running'
  })
}

export function createBookmark(input: CreateBookmark, tags: string[] = []): Bookmark {
  const url = webUrl(input.url)
  const purpose = input.purpose ?? 'learn'
  if (!purposes.includes(purpose)) invalid('收藏用途无效')
  const existing = bookmarks.find((bookmark) => bookmark.url === url.href)
  if (existing) return existing

  const bookmark: Bookmark = {
    id: mockId(),
    url: url.href,
    title: input.title?.trim() || url.hostname,
    domain: url.hostname,
    purpose,
    ai_suggested_purpose: null,
    summary: '',
    scrape_status: 'pending',
    enrich_status: 'pending',
    tags: [...tags],
    badges: [],
    source: input.source ?? 'web',
    error_msg: '',
    created_at: timestamp(),
    updated_at: timestamp(),
  }
  bookmarks.unshift(bookmark)
  queueEnrichment(bookmark, input.selected_text)
  return bookmark
}

function listBookmarks(query?: BookmarkQuery | void) {
  const { q, purpose, limit_per_group = Infinity } = query ?? {}
  if (purpose && !purposes.includes(purpose)) invalid('收藏用途无效')
  if (limit_per_group !== Infinity && (!Number.isInteger(limit_per_group) || limit_per_group < 1)) {
    invalid('每组返回数量必须为正整数')
  }
  const counts = new Map<Bookmark['purpose'], number>()
  return bookmarks.filter((item) => (!purpose || item.purpose === purpose) &&
    matches(q, item.title, item.url, item.summary, ...item.tags))
    .sort((a, b) => b.updated_at.localeCompare(a.updated_at))
    .filter((item) => {
      const used = counts.get(item.purpose) ?? 0
      if (used >= limit_per_group) return false
      counts.set(item.purpose, used + 1)
      return true
    })
}

export const bookmarkHandlers = {
  listBookmarks,
  bookmarkGroups(): BookmarkGroups {
    const total = bookmarks.length
    const summarized = bookmarks.filter((item) => item.enrich_status === 'ready').length
    return {
      stats: {
        group_count: purposes.length,
        total,
        week_new: bookmarks.filter((item) => Date.parse(item.created_at) >= Date.now() - 7 * dayMs).length,
        ai_summarized_pct: total ? Math.round(100 * summarized / total) : 0,
      },
      groups: purposes.map((purpose) => {
        const items = listBookmarks({ purpose })
        return { purpose, count: items.length, ai_summary: groupSummaries[purpose], items: items.slice(0, 3) }
      }),
    }
  },
  createBookmark: (input: CreateBookmark) => createBookmark(input),
  editBookmark({ id, body }: RestInput<'editBookmark'>) {
    const item = bookmarkById(id)
    if (body.purpose !== undefined && !purposes.includes(body.purpose)) invalid('收藏用途无效')
    if (body.title !== undefined) item.title = body.title.trim() || item.domain
    if (body.purpose !== undefined) item.purpose = body.purpose
    if (body.tags !== undefined) item.tags = [...body.tags]
    item.updated_at = timestamp()
    return item
  },
  deleteBookmark(id: string) {
    const item = bookmarkById(id)
    bookmarks.splice(bookmarks.indexOf(item), 1)
    return null
  },
  reEnrichBookmark(id: string) {
    const item = bookmarkById(id)
    queueEnrichment(item, '', true)
    return { status: 'queued' } as const
  },
  bookmarkDigest() {
    if (!bookmarks.length) throw new ApiError('暂无收藏整理', 40401, 404)
    const since = Date.now() - 7 * dayMs
    const recent = bookmarks.filter(({ created_at }) => Date.parse(created_at) >= since)
    const byPurpose = purposes.map((purpose) => ({
      purpose,
      items: recent.filter((bookmark) => bookmark.purpose === purpose),
    })).filter(({ items }) => items.length).sort((a, b) => b.items.length - a.items.length)
    const strongest = byPurpose[0]
    const lead = strongest?.items.slice(0, 2).map(({ title }) => title).join('、')
    return {
      digest_date: timestamp().slice(0, 10),
      content: strongest
        ? `过去 7 天新增 ${recent.length} 项收藏，分布在 ${byPurpose.length} 个用途。收藏最多的一组有 ${strongest.items.length} 项，可以先看看 ${lead}，把值得继续读的资料排入本周计划。`
        : '过去 7 天没有新增收藏。可以从现有分组中回看之前保存的项目和资料。',
      highlights: byPurpose.slice(0, 3).map(({ purpose }) => groupSummaries[purpose]),
    }
  },
}
