import type { Bookmark, BookmarkCategory, BookmarkCategoryInput, BookmarkGroups, BookmarkQuery, CreateBookmark } from '../types/bookmarks'
import type { RestInput } from '../types/rest'
import { emitMockEvent } from './events'
import { queueJob } from './jobs'
import { bookmarks } from './seed-bookmarks'
import { dayMs, findItem, invalid, matches, mockId, timestamp, webUrl } from './utils'

const categories: BookmarkCategory[] = [
  { purpose: 'learn', name: '想学', icon: 'book' },
  { purpose: 'use', name: '想用', icon: 'rocket' },
  { purpose: 'reference', name: '参考', icon: 'bookmark' },
  { purpose: 'interview', name: '面试', icon: 'briefcase' },
  { purpose: 'inspire', name: '灵感', icon: 'lightbulb' },
  { purpose: 'tool', name: '工具', icon: 'wrench' },
]

function categoryByPurpose(purpose: string) {
  const category = categories.find((item) => item.purpose === purpose)
  if (!category) invalid('请选择现有分类')
  return category
}

function categoryDetails(input: BookmarkCategoryInput, purpose?: string) {
  const name = input.name.trim()
  const icons = ['book', 'rocket', 'bookmark', 'briefcase', 'lightbulb', 'wrench', 'frontend', 'backend', 'database', 'robot', 'calendar', 'star', 'folder']
  if (!name || [...name].length > 40 || !icons.includes(input.icon)) invalid('分类名称或图标无效')
  if (categories.some((category) => category.purpose !== purpose && category.name.toLowerCase() === name.toLowerCase())) invalid('分类名称已存在')
  return { name, icon: input.icon }
}

const catalogTags = new Set(bookmarks.flatMap(({ tags }) => tags))

function normalizeTags(values: string[]) {
  return [...new Set(values.map((name) => name.trim()).filter(Boolean))]
}

function changeTag(previous: string, name: string) {
  catalogTags.delete(previous)
  for (const bookmark of bookmarks) {
    bookmark.tags = normalizeTags(bookmark.tags.map((tag) => tag.trim() === previous ? name : tag))
  }
}

function bookmarkById(id: string) {
  return findItem(bookmarks, (item) => item.id === id, '收藏')
}

function queueEnrichment(item: Bookmark, selectedText = '') {
  return queueJob(`bookmark:${item.id}`, 700, () => {
    if (!bookmarks.includes(item)) return
    item.scrape_status = selectedText ? 'success' : 'degraded'
    item.enrich_status = 'ready'
    item.ai_suggested_purpose = item.purpose
    item.updated_at = timestamp()
    emitMockEvent('bookmark.ready', { bookmark_id: item.id, status: 'ready' })
  })
}

export function createBookmark(input: CreateBookmark, tags = input.tags ?? []): Bookmark {
  const url = webUrl(input.url)
  const { purpose } = input
  categoryByPurpose(purpose)
  const existing = bookmarks.find((bookmark) => bookmark.url === url.href)
  if (existing) return existing

  const bookmark: Bookmark = {
    id: mockId(),
    url: url.href,
    title: input.title?.trim() || url.hostname,
    domain: url.hostname,
    purpose,
    ai_suggested_purpose: null,
    scrape_status: 'pending',
    enrich_status: 'pending',
    tags: normalizeTags(tags),
    badges: [],
    source: input.source ?? 'web',
    error_msg: '',
    created_at: timestamp(),
    updated_at: timestamp(),
  }
  for (const name of bookmark.tags) catalogTags.add(name)
  bookmarks.unshift(bookmark)
  queueEnrichment(bookmark, input.selected_text)
  return bookmark
}

function listBookmarks(query?: BookmarkQuery | void) {
  const { q, purpose, limit_per_group = Infinity } = query ?? {}
  if (purpose) categoryByPurpose(purpose)
  if (limit_per_group !== Infinity && (!Number.isInteger(limit_per_group) || limit_per_group < 1)) {
    invalid('每组返回数量必须为正整数')
  }
  const counts = new Map<Bookmark['purpose'], number>()
  return bookmarks.filter((item) => (!purpose || item.purpose === purpose) &&
    matches(q, item.title, item.url, ...item.tags))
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
    return {
      stats: {
        group_count: categories.length,
        total,
        week_new: bookmarks.filter((item) => Date.parse(item.created_at) >= Date.now() - 7 * dayMs).length,
      },
      groups: categories.map((category) => {
        const items = listBookmarks({ purpose: category.purpose })
        return { ...category, count: items.length, items: items.slice(0, 3) }
      }),
    }
  },
  createBookmark: (input: CreateBookmark) => createBookmark(input),
  editBookmark({ id, body }: RestInput<'editBookmark'>) {
    const item = bookmarkById(id)
    if (body.purpose !== undefined) categoryByPurpose(body.purpose)
    if (body.title !== undefined) item.title = body.title.trim() || item.domain
    if (body.purpose !== undefined) item.purpose = body.purpose
    if (body.tags !== undefined) {
      item.tags = normalizeTags(body.tags)
      for (const name of item.tags) catalogTags.add(name)
    }
    item.updated_at = timestamp()
    return item
  },
  deleteBookmark(id: string) {
    const item = bookmarkById(id)
    bookmarks.splice(bookmarks.indexOf(item), 1)
    return null
  },
  listBookmarkTags() {
    const counts = new Map([...catalogTags].map((name) => [name, 0]))
    for (const bookmark of bookmarks) {
      for (const name of normalizeTags(bookmark.tags)) counts.set(name, (counts.get(name) ?? 0) + 1)
    }
    return [...counts].map(([name, count]) => ({ name, count })).sort((a, b) => a.name.localeCompare(b.name))
  },
  saveBookmarkTag({ name: input, previous }: RestInput<'saveBookmarkTag'>) {
    const name = input.trim()
    if (!name || [...name].length > 80) invalid('标签名称须为 1 到 80 个字符')
    if (previous && !bookmarkHandlers.listBookmarkTags().some((tag) => tag.name === previous)) invalid('标签不存在')
    if (name === previous) return null
    if (bookmarkHandlers.listBookmarkTags().some((tag) => tag.name === name)) invalid('标签名称已存在')
    if (previous) changeTag(previous, name)
    catalogTags.add(name)
    return null
  },
  deleteBookmarkTag(name: string) {
    if (!bookmarkHandlers.listBookmarkTags().some((tag) => tag.name === name)) invalid('标签不存在')
    changeTag(name, '')
    return null
  },
  createBookmarkCategory(input: BookmarkCategoryInput) {
    const category = { ...categoryDetails(input), purpose: mockId() }
    categories.push(category)
    return category
  },
  updateBookmarkCategory(input: BookmarkCategory) {
    const category = categoryByPurpose(input.purpose)
    Object.assign(category, categoryDetails(input, input.purpose))
    return category
  },
  orderBookmarkCategories({ order }: RestInput<'orderBookmarkCategories'>) {
    if (order.length !== categories.length || new Set(order).size !== order.length) invalid('分类排序无效')
    const sorted = order.map(categoryByPurpose)
    categories.splice(0, categories.length, ...sorted)
    return null
  },
  deleteBookmarkCategory({ purpose, target }: RestInput<'deleteBookmarkCategory'>) {
    const category = categoryByPurpose(purpose)
    if (categories.length < 2 || target === purpose) invalid('至少保留一个分类，并选择其他分类迁入')
    if (target) categoryByPurpose(target)
    const items = bookmarks.filter((item) => item.purpose === purpose)
    if (items.length && !target) invalid('请选择迁入分类')
    if (target) {
      for (const item of items) item.purpose = target
    }
    categories.splice(categories.indexOf(category), 1)
    return null
  },
}
