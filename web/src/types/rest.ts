import type { Bookmark, BookmarkDigest, BookmarkGroups, BookmarkQuery, CreateBookmark, EditBookmark } from './bookmarks'
import type {
  Conversation, ConversationMessage, ConversationShare, CreateConversation, DocumentTags, DocumentQuery, DocumentUpload,
  Feedback, KnowledgeChunk, KnowledgeDocument, KnowledgeStats, ReviewAction, RssFeed, RssInput,
} from './knowledge'
import type { PrOverview, PrQuery, PullRequest } from './prs'
import type { ReportIssue, SaveRecommendation, WeeklyReport } from './reports'
import type {
  EditReviewCard, ReviewCard, ReviewQueueQuery, ReviewRating, ReviewSchedule, ReviewSource, ReviewStats,
} from './reviews'
import type { CatchUpResult, GlobalSearch, QueuedJob, SyncStatus } from './system'

export interface ApiEnvelope<T> {
  code: number
  data: T | null
  msg: string
}

type Operation<Input, Output> = { input: Input; output: Output }
type Update<Body> = { id: string; body: Body }

export interface RestOperations {
  syncStatus: Operation<void, SyncStatus>
  catchUp: Operation<void, CatchUpResult>
  search: Operation<{ q: string }, GlobalSearch>

  listBookmarks: Operation<BookmarkQuery | void, Bookmark[]>
  bookmarkGroups: Operation<void, BookmarkGroups>
  createBookmark: Operation<CreateBookmark, Bookmark>
  editBookmark: Operation<Update<EditBookmark>, Bookmark>
  deleteBookmark: Operation<string, null>
  reEnrichBookmark: Operation<string, QueuedJob>
  bookmarkDigest: Operation<void, BookmarkDigest>

  listDocuments: Operation<DocumentQuery | void, KnowledgeDocument[]>
  uploadDocument: Operation<DocumentUpload, KnowledgeDocument>
  addWeb: Operation<{ url: string; title?: string; tags?: DocumentTags }, KnowledgeDocument>
  addRss: Operation<RssInput, RssFeed>
  deleteDocument: Operation<string, null>
  reindexDocument: Operation<string, QueuedJob>
  getChunk: Operation<string, KnowledgeChunk>
  listConversations: Operation<void, Conversation[]>
  createConversation: Operation<CreateConversation | void, Conversation>
  listMessages: Operation<string, ConversationMessage[]>
  shareConversation: Operation<string, ConversationShare>
  saveNote: Operation<string, ConversationMessage>
  setFeedback: Operation<Update<{ feedback: Feedback }>, ConversationMessage>
  reviewAction: Operation<Update<{ action: ReviewAction }>, ConversationMessage>
  knowledgeStats: Operation<void, KnowledgeStats>

  listReports: Operation<void, ReportIssue[]>
  latestReport: Operation<void, WeeklyReport>
  getReport: Operation<string, WeeklyReport>
  generateReport: Operation<void, QueuedJob>
  bookmarkRecommendation: Operation<SaveRecommendation, Bookmark>

  listPrs: Operation<PrQuery | void, PullRequest[]>
  prOverview: Operation<void, PrOverview>
  syncPrs: Operation<void, QueuedJob>
  ackPr: Operation<string, PullRequest>

  reviewSources: Operation<void, ReviewSource[]>
  reviewQueue: Operation<ReviewQueueQuery | void, ReviewCard[]>
  rateCard: Operation<Update<{ rating: ReviewRating }>, ReviewSchedule>
  editCard: Operation<Update<EditReviewCard>, ReviewCard>
  reviewStats: Operation<void, ReviewStats>
}

export type OperationName = keyof RestOperations
export type RestInput<Name extends OperationName> = RestOperations[Name]['input']
export type RestOutput<Name extends OperationName> = RestOperations[Name]['output']
