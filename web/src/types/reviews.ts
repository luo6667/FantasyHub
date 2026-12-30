export type ReviewCategory = 'frontend' | 'backend' | 'database' | 'ai_agent' | 'engineering' | 'other'
export type ReviewOrder = 'normal' | 'random'

export type SourceType = 'markdown' | 'pdf'
export type DocStatus = 'pending' | 'parsing' | 'ready' | 'failed'

export interface ReviewExcerpt {
  content: string
  heading_path: string
  page_no: number | null
}

export type ReviewRating = 'forgot' | 'vague' | 'remembered'
export type MasteryState = 'new' | 'learning' | 'fading' | 'mastered'
export type ReviewFilter = 'all' | 'due' | 'learning' | 'mastered'

export interface ReviewSource {
  doc_id: string
  title: string
  categories: ReviewCategory[]
  source_type: SourceType
  status: DocStatus
  error_msg: string
  file_size_bytes: number
  card_count: number
  due_count: number
  learning_count: number
  mastered_count: number
}

export interface ReviewQueueQuery {
  doc_id?: string
  filter?: ReviewFilter
}

export interface ReviewSchedule {
  next_review_at: string
  interval_days: number
  mastery_state: MasteryState
}

export interface ReviewCard extends ReviewSchedule {
  id: string
  doc_id: string
  chunk_id: string | null
  heading_path: string
  question: string
  answer: string
  hint: string
  difficulty: 'easy' | 'medium' | 'hard'
  tags: string[]
  review_count: number
  last_reviewed_at: string | null
}

export interface ReviewRoundQuery extends ReviewQueueQuery {
  order?: ReviewOrder
  categories?: ReviewCategory[]
  q?: string
  round_id?: string
  cursor?: number
  direction?: 'next' | 'previous'
}

export interface ReviewRoundCard extends ReviewCard {
  position: number
  source_title: string
}

export interface ReviewRound {
  round_id: string
  items: ReviewRoundCard[]
  total: number
  available: number
  completed: number
  before: boolean
  after: boolean
}

export type EditReviewCard = Partial<Pick<ReviewCard, 'question' | 'answer' | 'tags'>> & {
  mastery_state?: 'mastered'
}

export interface ReviewRecord {
  card_id: string
  question: string
  rating: ReviewRating
  interval_days: number
  reviewed_at: string
}

export interface ReviewStats {
  mastery_distribution: Record<MasteryState, number>
  forgetting_curve: { day: number; retention: number }[]
  recent_reviews: ReviewRecord[]
  today_progress: { reviewed_count: number; due_count: number }
}
