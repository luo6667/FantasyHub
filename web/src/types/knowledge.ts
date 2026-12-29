export type DocStatus = 'pending' | 'parsing' | 'embedding' | 'ready' | 'failed'
export type SourceType = 'markdown' | 'pdf' | 'rss' | 'web'
export type Feedback = 'up' | 'down' | ''
export type ReviewAction = 'approve' | 'needs_edit'
export type AnswerReviewStatus = 'none' | 'pending' | 'ready' | 'approved' | 'needs_edit' | 'failed'

export const knowledgeCategories = {
  frontend: '前端',
  backend: '后端',
  database: '数据库',
  ai_agent: 'AI Agent',
  algorithms: '算法',
  handcoding: '手撕',
} as const

export type KnowledgeCategory = keyof typeof knowledgeCategories

export interface DocumentTags {
  category_ids: KnowledgeCategory[]
  tag_ids: string[]
}

export interface KnowledgeTag {
  id: string
  name: string
}

export interface KnowledgeDocument {
  id: string
  title: string
  source_type: SourceType
  source_url: string
  file_size_bytes: number
  status: DocStatus
  chunk_count: number
  card_count: number
  error_msg: string
  last_synced_at: string | null
  created_at: string
  updated_at: string
  tags?: DocumentTags
}

export interface DocumentQuery {
  source_type?: SourceType
  q?: string
  status?: DocStatus
}

export interface RssInput {
  feed_url: string
  title?: string
  tags?: DocumentTags
}

export type DocumentUpload = File | { file: File; tags: DocumentTags }

export interface RssFeed {
  id: string
  feed_url: string
  title: string
  item_count: number
  status: 'active' | 'error' | 'paused'
  last_fetched_at: string | null
}

export interface Citation {
  num: number
  chunk_id: string
  doc_id: string
  doc_title: string
  heading_path: string
  page_no: number | null
  snippet: string
  score: number
}

export interface KnowledgeChunk {
  chunk_id: string
  doc_id: string
  doc_title: string
  heading_path: string
  page_no: number | null
  content: string
  previous_context: string
  next_context: string
}

export interface CreateConversation {
  title?: string
  selected_doc_ids?: string[]
}

export interface Conversation {
  id: string
  title: string
  selected_doc_ids: string[]
  created_at: string
  updated_at: string
}

export interface ConversationShare {
  share_token: string
  url: string
}

export interface AnswerReview {
  score: number
  citation_total: number
  citation_verified: number
  consistency: 'pass' | 'warning' | 'fail'
  warnings: { claim: string; severity: 'info' | 'warning' | 'error' }[]
  summary: string
}

export interface ConversationMessage {
  id: string
  conversation_id: string
  role: 'user' | 'assistant'
  content: string
  citations: Citation[]
  review_status: AnswerReviewStatus
  review_result: AnswerReview | null
  latency_ms: number
  is_saved_note: boolean
  feedback: Feedback
  created_at: string
}

export interface ConversationSnapshot {
  title: string
  messages: ConversationMessage[]
}

export interface KnowledgeStats {
  question_count: number
  cited_doc_count: number
  avg_latency_ms: number
  related_keywords: string[]
  related_documents: Pick<KnowledgeDocument, 'id' | 'title' | 'source_type'>[]
}

export interface ChatRequest {
  conversation_id: string
  question: string
  selected_doc_ids: string[]
}
