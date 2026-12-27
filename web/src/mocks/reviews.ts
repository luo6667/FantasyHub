import type { RestInput } from '../types/rest'
import type { MasteryState, ReviewCard, ReviewQueueQuery, ReviewRating, ReviewSchedule, ReviewStats } from '../types/reviews'
import { documents, reviewCards, reviewRecords } from './seed-knowledge'
import { dayMs, findItem, invalid, timestamp } from './utils'

const daysForRating: Record<ReviewRating, number> = { forgot: 1, vague: 3, remembered: 7 }
const stateForRating: Record<ReviewRating, MasteryState> = { forgot: 'fading', vague: 'learning', remembered: 'mastered' }

function isDue(card: ReviewCard) {
  return Date.parse(card.next_review_at) <= Date.now()
}

export const dueReviewCount = () => reviewCards.filter(isDue).length

function cardById(id: string) {
  return findItem(reviewCards, (item) => item.id === id, '复习卡片')
}

export const reviewHandlers = {
  reviewSources() {
    return documents.flatMap(({ id, title, source_type, status, file_size_bytes }) => {
      const cards = reviewCards.filter((card) => card.doc_id === id)
      if (!cards.length) return []
      return [{ doc_id: id, title, source_type, status, file_size_bytes, card_count: cards.length, due_count: cards.filter(isDue).length }]
    })
  },
  reviewQueue(query?: ReviewQueueQuery | void) {
    const { doc_id, filter = 'all' } = query ?? {}
    if (!['all', 'due', 'learning', 'mastered'].includes(filter)) invalid('复习筛选条件无效')
    return reviewCards.filter((card) => {
      if (doc_id && card.doc_id !== doc_id) return false
      if (filter === 'all') return true
      if (filter === 'due') return isDue(card)
      return card.mastery_state === filter
    }).sort((a, b) => a.next_review_at.localeCompare(b.next_review_at))
  },
  rateCard({ id, body: { rating } }: RestInput<'rateCard'>): ReviewSchedule {
    if (!Object.hasOwn(daysForRating, rating)) invalid('评分无效')
    const card = cardById(id)
    const interval_days = daysForRating[rating]
    const mastery_state = stateForRating[rating]
    const next_review_at = timestamp(interval_days * dayMs)
    const reviewed_at = timestamp()
    Object.assign(card, { interval_days, mastery_state, next_review_at, last_reviewed_at: reviewed_at })
    card.review_count += 1
    reviewRecords.unshift({ card_id: id, question: card.question, rating, interval_days, reviewed_at })
    return { next_review_at, interval_days, mastery_state }
  },
  editCard({ id, body }: RestInput<'editCard'>) {
    const card = cardById(id)
    if (body.mastery_state !== undefined && body.mastery_state !== 'mastered') invalid('掌握状态无效')
    if (body.question !== undefined && !body.question.trim()) invalid('问题不能为空')
    if (body.answer !== undefined && !body.answer.trim()) invalid('答案不能为空')
    if (body.question !== undefined) card.question = body.question.trim()
    if (body.answer !== undefined) card.answer = body.answer.trim()
    if (body.mastery_state === 'mastered') {
      card.mastery_state = 'mastered'
      card.interval_days = 7
      card.next_review_at = timestamp(7 * dayMs)
    }
    return card
  },
  reviewStats(): ReviewStats {
    const mastery_distribution = { mastered: 0, learning: 0, fading: 0, new: 0 }
    for (const card of reviewCards) mastery_distribution[card.mastery_state] += 1
    const startOfDay = new Date().setHours(0, 0, 0, 0)

    return {
      mastery_distribution,
      forgetting_curve: [
        { day: 0, retention: 100 }, { day: 1, retention: 79 }, { day: 3, retention: 62 },
        { day: 7, retention: 43 }, { day: 14, retention: 29 }, { day: 30, retention: 15 },
      ],
      recent_reviews: reviewRecords.slice(0, 8),
      today_progress: {
        reviewed_count: reviewRecords.filter(({ reviewed_at }) => Date.parse(reviewed_at) >= startOfDay).length,
        due_count: dueReviewCount(),
      },
    }
  },
}
