import type { AxiosRequestConfig } from 'axios'
import type { OperationName, RestInput } from '../types/rest'

type Routes = { [Name in OperationName]: (input: RestInput<Name>) => AxiosRequestConfig }

function byId(path: string, id: string, action = '') {
  return `${path}/${encodeURIComponent(id)}${action}`
}

export const routes: Routes = {
  syncStatus: () => ({ method: 'GET', url: '/system/sync-status' }),
  catchUp: () => ({ method: 'POST', url: '/system/catch-up' }),
  search: (params) => ({ method: 'GET', url: '/system/search', params }),

  listBookmarks: (params) => ({ method: 'GET', url: '/bookmarks', params }),
  bookmarkGroups: () => ({ method: 'GET', url: '/bookmarks/groups' }),
  createBookmark: (data) => ({ method: 'POST', url: '/bookmarks', data }),
  editBookmark: ({ id, body }) => ({ method: 'PATCH', url: byId('/bookmarks', id), data: body }),
  deleteBookmark: (id) => ({ method: 'DELETE', url: byId('/bookmarks', id) }),
  reEnrichBookmark: (id) => ({ method: 'POST', url: byId('/bookmarks', id, '/re-enrich') }),
  bookmarkDigest: () => ({ method: 'GET', url: '/bookmarks/daily-digest' }),

  listDocuments: (params) => ({ method: 'GET', url: '/kb/documents', params }),
  uploadDocument: (input) => {
    const data = new FormData()
    data.append('file', input instanceof File ? input : input.file)
    return { method: 'POST', url: '/kb/documents/upload', data }
  },
  addWeb: ({ url, title }) => ({ method: 'POST', url: '/kb/web', data: { url, title } }),
  addRss: ({ feed_url, title }) => ({ method: 'POST', url: '/kb/rss', data: { feed_url, title } }),
  deleteDocument: (id) => ({ method: 'DELETE', url: byId('/kb/documents', id) }),
  reindexDocument: (id) => ({ method: 'POST', url: byId('/kb/documents', id, '/reindex') }),
  getChunk: (id) => ({ method: 'GET', url: byId('/kb/chunks', id) }),
  listConversations: () => ({ method: 'GET', url: '/kb/conversations' }),
  createConversation: (data) => ({ method: 'POST', url: '/kb/conversations', data: data ?? {} }),
  listMessages: (id) => ({ method: 'GET', url: byId('/kb/conversations', id, '/messages') }),
  shareConversation: (id) => ({ method: 'POST', url: byId('/kb/conversations', id, '/share') }),
  saveNote: (id) => ({ method: 'POST', url: byId('/kb/messages', id, '/save-note') }),
  setFeedback: ({ id, body }) => ({ method: 'POST', url: byId('/kb/messages', id, '/feedback'), data: body }),
  reviewAction: ({ id, body }) => ({ method: 'POST', url: byId('/kb/messages', id, '/review-action'), data: body }),
  knowledgeStats: () => ({ method: 'GET', url: '/kb/stats' }),

  listReports: () => ({ method: 'GET', url: '/reports' }),
  latestReport: () => ({ method: 'GET', url: '/reports/latest' }),
  getReport: (id) => ({ method: 'GET', url: byId('/reports', id) }),
  generateReport: () => ({ method: 'POST', url: '/reports/generate' }),
  bookmarkRecommendation: (data) => ({ method: 'POST', url: '/reports/recommendations/bookmark', data }),

  listPrs: (params) => ({ method: 'GET', url: '/prs', params }),
  prOverview: () => ({ method: 'GET', url: '/prs/overview' }),
  syncPrs: () => ({ method: 'POST', url: '/prs/sync' }),
  ackPr: (id) => ({ method: 'POST', url: byId('/prs', id, '/ack') }),

  reviewSources: () => ({ method: 'GET', url: '/reviews/sources' }),
  reviewQueue: (params) => ({ method: 'GET', url: '/reviews/queue', params }),
  rateCard: ({ id, body }) => ({ method: 'POST', url: byId('/reviews', id, '/rate'), data: body }),
  editCard: ({ id, body }) => ({ method: 'PATCH', url: byId('/reviews', id), data: body }),
  reviewStats: () => ({ method: 'GET', url: '/reviews/stats' }),
}
