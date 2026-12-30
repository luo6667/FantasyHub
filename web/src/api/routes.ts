import type { AxiosRequestConfig } from 'axios'
import type { OperationName, RestInput } from '../types/rest'

type Routes = { [Name in OperationName]: (input: RestInput<Name>) => AxiosRequestConfig }

function byId(path: string, id: string, action = '') {
  return `${path}/${encodeURIComponent(id)}${action}`
}

export const routes: Routes = {
  bookmarkPage: (params) => ({ method: 'GET', url: '/bookmarks', params }),
  bookmarkTagPage: (params) => ({ method: 'GET', url: '/bookmarks/tags', params }),
  reportDetail: (issue) => ({ method: 'GET', url: byId('/reports', issue || 'latest'), params: { compact: true } }),
  trendingPage: ({ issue, ...params }) => ({ method: 'GET', url: byId('/reports', issue, '/trending'), params }),
  recommendationPage: ({ issue, ...params }) => ({ method: 'GET', url: byId('/reports', issue, '/recommendations'), params }),
  reportPage: (params) => ({ method: 'GET', url: '/reports', params }),
  prPage: (params) => ({ method: 'GET', url: '/prs', params }),
  reviewCardPage: (params) => ({ method: 'GET', url: '/reviews/queue', params }),
  reviewPointPage: ({ id, ...params }) => ({ method: 'GET', url: byId('/reviews/sources', id, '/points'), params }),
  reviewSourcePage: (params) => ({ method: 'GET', url: '/reviews/sources', params }),
  syncStatus: () => ({ method: 'GET', url: '/system/sync-status' }),
  catchUp: () => ({ method: 'POST', url: '/system/catch-up' }),
  search: (params) => ({ method: 'GET', url: '/system/search', params }),

  listBookmarks: (params) => ({ method: 'GET', url: '/bookmarks', params }),
  bookmarkGroups: () => ({ method: 'GET', url: '/bookmarks/groups' }),
  createBookmark: (data) => ({ method: 'POST', url: '/bookmarks', data }),
  editBookmark: ({ id, body }) => ({ method: 'PATCH', url: byId('/bookmarks', id), data: body }),
  deleteBookmark: (id) => ({ method: 'DELETE', url: byId('/bookmarks', id) }),
  listBookmarkTags: () => ({ method: 'GET', url: '/bookmarks/tags' }),
  saveBookmarkTag: (data) => ({ method: 'POST', url: '/bookmarks/tags', data }),
  deleteBookmarkTag: (name) => ({ method: 'DELETE', url: '/bookmarks/tags', params: { name } }),
  createBookmarkCategory: (data) => ({ method: 'POST', url: '/bookmarks/groups', data }),
  updateBookmarkCategory: ({ purpose, ...data }) => ({ method: 'PATCH', url: `/bookmarks/groups/${encodeURIComponent(purpose)}`, data }),
  orderBookmarkCategories: (data) => ({ method: 'PATCH', url: '/bookmarks/groups/order', data }),
  deleteBookmarkCategory: ({ purpose, target }) => ({ method: 'DELETE', url: `/bookmarks/groups/${encodeURIComponent(purpose)}`, params: { target } }),

  listReports: () => ({ method: 'GET', url: '/reports' }),
  latestReport: () => ({ method: 'GET', url: '/reports/latest' }),
  getReport: (id) => ({ method: 'GET', url: byId('/reports', id) }),
  generateReport: () => ({ method: 'POST', url: '/reports/generate' }),
  bookmarkRecommendation: (data) => ({ method: 'POST', url: '/reports/recommendations/bookmark', data }),

  listPrs: (params) => ({ method: 'GET', url: '/prs', params }),
  prOverview: () => ({ method: 'GET', url: '/prs/overview' }),
  syncPrs: () => ({ method: 'POST', url: '/prs/sync' }),
  ackPr: (id) => ({ method: 'POST', url: byId('/prs', id, '/ack') }),

  deleteReviewSource: (id) => ({ method: 'DELETE', url: byId('/reviews/sources', id) }),
  uploadReviewSource: ({ file, categories }) => {
    const data = new FormData()
    data.append('file', file)
    for (const category of categories) data.append('categories', category)
    return { method: 'POST', url: '/reviews/sources/upload', data }
  },
  setReviewCategories: ({ id, body }) => ({ method: 'PATCH', url: byId('/reviews/sources', id, '/categories'), data: body }),
  deleteReviewCard: (id) => ({ method: 'DELETE', url: byId('/reviews', id) }),
  retryReviewSource: (id) => ({ method: 'POST', url: byId('/reviews/sources', id, '/retry') }),
  reviewPoints: (id) => ({ method: 'GET', url: byId('/reviews/sources', id, '/points') }),
  reviewExcerpt: (id) => ({ method: 'GET', url: byId('/reviews/excerpts', id) }),
  reviewSources: () => ({ method: 'GET', url: '/reviews/sources' }),
  reviewQueue: (params) => ({ method: 'GET', url: '/reviews/queue', params }),
  rateCard: ({ id, body }) => ({ method: 'POST', url: byId('/reviews', id, '/rate'), data: body }),
  editCard: ({ id, body }) => ({ method: 'PATCH', url: byId('/reviews', id), data: body }),
  reviewStats: () => ({ method: 'GET', url: '/reviews/stats' }),
}
