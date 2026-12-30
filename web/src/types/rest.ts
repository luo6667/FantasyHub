import type { Bookmark, BookmarkCategory, BookmarkCategoryInput, BookmarkGroups, BookmarkQuery, BookmarkTag, CreateBookmark, EditBookmark } from './bookmarks'
import type { ReportIssue, WeeklyReport, TrendingRepo, TrendingStreak } from './reports'
import type {
  EditReviewCard, ReviewCard, ReviewCategory, ReviewExcerpt, ReviewQueueQuery, ReviewRound, ReviewRoundQuery, ReviewRating, ReviewSchedule, ReviewSource, ReviewStats,
} from './reviews'
import type { CatchUpResult, GlobalSearch, QueuedJob, SyncStatus } from './system'

export interface ApiEnvelope<T> {
  code: number
  data: T | null
  msg: string
}

type Operation<Input, Output> = { input: Input; output: Output }
type Update<Body> = { id: string; body: Body }

export interface PageQuery { page: number; page_size: number; q?: string; focus?: string }
export interface ListPage<T> { items: T[]; page: number; page_size: number; total: number }

export type TrendingPeriod = 'weekly' | 'monthly'
export interface LiveTrendingPage extends ListPage<{ item: TrendingRepo; rank: number }> {
  languages: string[]
  has_ai: boolean
  fetched_at: string
  stale: boolean
}

export interface RestOperations {
  bookmarkPage: Operation<PageQuery & BookmarkQuery, ListPage<Bookmark>>
  bookmarkTagPage: Operation<PageQuery, ListPage<BookmarkTag>>
  reportDetail: Operation<string, WeeklyReport>
  reportStreaks: Operation<string, TrendingStreak[]>
  trendingPage: Operation<PageQuery & { issue: string; language: string }, ListPage<{ item: TrendingRepo; rank: number }>>
  liveTrendingPage: Operation<PageQuery & { period: TrendingPeriod; issue?: string; language: string }, LiveTrendingPage>
  reportPage: Operation<PageQuery, ListPage<ReportIssue>>
  reviewCardPage: Operation<PageQuery & { order: 'count_desc' | 'count_asc' }, ListPage<Pick<ReviewCard, 'id' | 'doc_id' | 'question' | 'review_count' | 'last_reviewed_at'> & { source_title: string }>>
  reviewPointPage: Operation<PageQuery & { id: string }, ListPage<ReviewCard>>
  reviewSourcePage: Operation<PageQuery & { filter: string; categories: ReviewCategory[] }, ListPage<ReviewSource>>
  syncStatus: Operation<void, SyncStatus>
  catchUp: Operation<void, CatchUpResult>
  search: Operation<{ q: string }, GlobalSearch>

  listBookmarks: Operation<BookmarkQuery | void, Bookmark[]>
  bookmarkGroups: Operation<void, BookmarkGroups>
  createBookmark: Operation<CreateBookmark, Bookmark>
  editBookmark: Operation<Update<EditBookmark>, Bookmark>
  deleteBookmark: Operation<string, null>
  listBookmarkTags: Operation<void, BookmarkTag[]>
  saveBookmarkTag: Operation<{ name: string; previous?: string }, null>
  deleteBookmarkTag: Operation<string, null>
  createBookmarkCategory: Operation<BookmarkCategoryInput, BookmarkCategory>
  updateBookmarkCategory: Operation<BookmarkCategory, BookmarkCategory>
  orderBookmarkCategories: Operation<{ order: string[] }, null>
  deleteBookmarkCategory: Operation<{ purpose: string; target?: string }, null>

  listReports: Operation<void, ReportIssue[]>
  latestReport: Operation<void, WeeklyReport>
  getReport: Operation<string, WeeklyReport>
  generateReport: Operation<void, QueuedJob>

  deleteReviewSource: Operation<string, null>
  uploadReviewSource: Operation<{ file: File; categories: ReviewCategory[] }, ReviewSource>
  setReviewCategories: Operation<Update<{ categories: ReviewCategory[] }>, null>
  deleteReviewCard: Operation<string, null>
  retryReviewSource: Operation<string, QueuedJob>
  reviewPoints: Operation<string, ReviewCard[]>
  reviewExcerpt: Operation<string, ReviewExcerpt>
  reviewSources: Operation<void, ReviewSource[]>
  reviewQueue: Operation<(ReviewQueueQuery & { q?: string }) | void, ReviewCard[]>
  reviewRound: Operation<ReviewRoundQuery, ReviewRound>
  reviewSource: Operation<string, ReviewSource>
  rateCard: Operation<Update<{ rating: ReviewRating; round_id?: string }>, ReviewSchedule>
  editCard: Operation<Update<EditReviewCard & { round_id?: string }>, ReviewCard>
  reviewStats: Operation<void, ReviewStats>
}

export type OperationName = keyof RestOperations
export type RestInput<Name extends OperationName> = RestOperations[Name]['input']
export type RestOutput<Name extends OperationName> = RestOperations[Name]['output']
