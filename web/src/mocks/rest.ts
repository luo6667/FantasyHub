import { isAiProject } from '../views/reports/presentation'
import { ApiError } from '../api/errors'
import type { ReviewFilter } from '../types/reviews'
import type { ListPage, PageQuery, ApiEnvelope, OperationName, RestInput, RestOutput } from '../types/rest'
import { bookmarkHandlers } from './bookmarks'
import { reportHandlers } from './reports'
import { reviewHandlers } from './reviews'
import { systemHandlers } from './system'
import { matches as matchesFields, pause } from './utils'

type Handlers = { [Name in OperationName]: (input: RestInput<Name>) => RestOutput<Name> }

function paginate<T>(rows: T[], query: PageQuery, id?: (item: T) => string): ListPage<T> {
  const index = id && query.focus ? rows.findIndex((item) => id(item) === query.focus) : -1
  const page = index >= 0 ? Math.floor(index / query.page_size) + 1
    : Math.min(query.page, Math.max(1, Math.ceil(rows.length / query.page_size)))
  return { items: rows.slice((page - 1) * query.page_size, page * query.page_size), total: rows.length, page, page_size: query.page_size }
}

const matches = (query: PageQuery, text: string) => !query.q || text.toLowerCase().includes(query.q.toLowerCase())

const handlers: Handlers = {
  bookmarkPage: (query) => paginate(bookmarkHandlers.listBookmarks(query), query, (item) => item.id),
  bookmarkTagPage: (query) => paginate(bookmarkHandlers.listBookmarkTags().filter((tag) => matches(query, tag.name)), query),
  reportDetail: (issue) => {
    const report = issue ? reportHandlers.getReport(issue) : reportHandlers.latestReport()
    return { ...report, project_languages: [...new Set(report.trending_repos.map((item) => item.lang).filter(Boolean))], has_ai_projects: report.trending_repos.some(isAiProject), trending_repos: [] }
  },
  trendingPage: (query) => paginate([...reportHandlers.getReport(query.issue).trending_repos]
    .sort((a, b) => b.delta_stars - a.delta_stars).map((item, index) => ({ item, rank: index + 1 }))
    .filter(({ item }) => (query.language === 'all' || (query.language === 'ai' ? isAiProject(item) : item.lang === query.language))
      && matches(query, [item.name, item.desc, item.lang].join(' '))), query),
  liveTrendingPage: (query) => {
    const projects = reportHandlers.latestReport().trending_repos
    const items = query.period === 'monthly'
      ? projects.map((item, index) => ({ ...item, delta_stars: item.delta_stars * 3 + 10 * index, ai_comment: '', sparkline: [] }))
      : [...projects]
    const rows = items.sort((a, b) => b.delta_stars - a.delta_stars).map((item, index) => ({ item, rank: index + 1 }))
      .filter(({ item }) => (query.language === 'all' || (query.language === 'ai' ? isAiProject(item) : item.lang === query.language))
        && matches(query, [item.name, item.desc, item.lang].join(' ')))
    return {
      ...paginate(rows, query), languages: [...new Set(items.map((item) => item.lang).filter(Boolean))],
      has_ai: items.some(isAiProject), fetched_at: new Date().toISOString(), stale: false,
    }
  },
  reportPage: (query) => paginate(reportHandlers.listReports().filter((issue) => matches(query, issue.issue_key + ' ' + issue.issue_no)), query),
  reviewCardPage: (query) => paginate(reviewHandlers.reviewQueue().filter((card) => matches(query, card.question))
    .sort((a, b) => (query.order === 'count_asc' ? 1 : -1) * (a.review_count - b.review_count))
    .map((card) => ({ ...card, source_title: reviewHandlers.reviewSources().find(({ doc_id }) => doc_id === card.doc_id)?.title ?? '' })), query),
  reviewPointPage: (query) => paginate(reviewHandlers.reviewQueue({ doc_id: query.id }).filter((card) => matches(query, card.question)), query),
  reviewSourcePage: (query) => {
    const filter = query.filter as ReviewFilter
    const cards = reviewHandlers.reviewQueue({ filter })
    const rows = reviewHandlers.reviewSources().filter((source) =>
      (!query.categories.length || query.categories.some((tag) => source.categories.includes(tag))) &&
      (filter === 'all' || cards.some((card) => card.doc_id === source.doc_id)) &&
      (matches(query, source.title) || cards.some((card) => card.doc_id === source.doc_id && matchesFields(query.q, card.question, card.answer, ...card.tags))))
    return paginate(rows, query, (source) => source.doc_id)
  },
  ...systemHandlers,
  ...bookmarkHandlers,
  ...reportHandlers,
  ...reviewHandlers,
}

export async function mockRequest<Name extends OperationName>(
  operation: Name,
  input: RestInput<Name>,
  signal?: AbortSignal,
): Promise<{ body: ApiEnvelope<RestOutput<Name>>; status: number }> {
  await pause(100, signal)
  signal?.throwIfAborted()
  try {
    return { body: { code: 0, data: structuredClone(handlers[operation](input)), msg: 'ok' }, status: 200 }
  } catch (error) {
    if (error instanceof ApiError && error.code !== null) {
      return { body: { code: error.code, data: null, msg: error.message }, status: error.status ?? 500 }
    }
    throw error
  }
}
