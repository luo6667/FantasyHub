import { ApiError } from '../api/errors'
import type { RestInput } from '../types/rest'
import type { MasteryState, ReviewCard, ReviewQueueQuery, ReviewRating, ReviewRecord, ReviewRound, ReviewRoundQuery, ReviewSchedule, ReviewSource, ReviewStats } from '../types/reviews'
import { dayMs, findItem, invalid, matches, mockId, timestamp } from './utils'

export const documents: ReviewSource[] = []
const reviewCards: ReviewCard[] = []
const reviewRecords: ReviewRecord[] = []

const daysForRating: Record<ReviewRating, number> = { forgot: 1, vague: 3, remembered: 7 }
const stateForRating: Record<ReviewRating, MasteryState> = { forgot: 'fading', vague: 'learning', remembered: 'mastered' }

function isDue(card: ReviewCard) {
  return Date.parse(card.next_review_at) <= Date.now()
}

export const dueReviewCount = () => reviewCards.filter(isDue).length

function cardById(id: string) {
  return findItem(reviewCards, (item) => item.id === id, '复习卡片')
}

const rounds = new Map<string, { ids: string[]; consumed: Set<string>; available: number }>()

function consume(roundId: string | undefined, cardId: string) {
  if (!roundId) return
  const round = rounds.get(roundId)
  if (!round?.ids.includes(cardId) || round.consumed.has(cardId)) throw new ApiError('卡片已处理', 40901, 409)
  round.consumed.add(cardId)
}

export const reviewHandlers = {
  reviewSources() { return documents },
  reviewSource(id: string) { return findItem(documents, (source) => source.doc_id === id, '复习资料') },
  reviewRound(query: ReviewRoundQuery): ReviewRound {
    const id = query.round_id ?? mockId()
    if (!query.round_id) {
      const categories = query.categories ?? []
      const titles = new Map(documents.filter((doc) => !categories.length || categories.some((tag) => doc.categories.includes(tag)))
        .map((doc) => [doc.doc_id, doc.title]))
      const available = reviewHandlers.reviewQueue({ filter: query.filter }).filter((card) => titles.has(card.doc_id))
      const ids = available.filter((card) => (!query.doc_id || query.doc_id === card.doc_id) &&
        matches(query.q, titles.get(card.doc_id) ?? '', card.question, card.answer, ...card.tags)).map((card) => card.id)
      if (query.order === 'random') {
        for (let index = ids.length - 1; index > 0; index--) {
          const swap = Math.floor(Math.random() * (index + 1))
          ;[ids[index], ids[swap]] = [ids[swap], ids[index]]
        }
      }
      if (rounds.size >= 100) {
        const oldest = rounds.keys().next().value
        if (oldest) rounds.delete(oldest)
      }
      rounds.set(id, { ids, consumed: new Set(), available: available.length })
    }
    const round = rounds.get(id)
    if (!round) throw new ApiError('复习队列已过期', 40401, 404)
    const byID = new Map(reviewCards.map((card) => [card.id, card]))
    const rows = round.ids.flatMap((cardId, index) => {
      const card = byID.get(cardId)
      return card && !round.consumed.has(cardId)
        ? [{ ...card, position: index + 1, source_title: reviewHandlers.reviewSource(card.doc_id).title }] : []
    })
    const cursor = query.cursor ?? 0
    const items = query.direction === 'previous'
      ? rows.filter((row) => !cursor || row.position < cursor).slice(-16)
      : rows.filter((row) => row.position > cursor).slice(0, 16)
    return { round_id: id, items, available: round.available, total: rows.length,
      completed: [...round.consumed].filter((cardId) => byID.has(cardId)).length,
      before: Boolean(items.length && rows[0].position < items[0].position),
      after: Boolean(items.length && rows.at(-1)!.position > items.at(-1)!.position) }
  },
  deleteReviewSource(id: string) {
    const document = findItem(documents, (item) => item.doc_id === id, '复习资料')
    documents.splice(documents.indexOf(document), 1)
    const ids = new Set(reviewCards.filter((card) => card.doc_id === id).map((card) => card.id))
    for (let index = reviewCards.length - 1; index >= 0; index--) {
      if (ids.has(reviewCards[index].id)) reviewCards.splice(index, 1)
    }
    for (let index = reviewRecords.length - 1; index >= 0; index--) {
      if (ids.has(reviewRecords[index].card_id)) reviewRecords.splice(index, 1)
    }
    return null
  },
  setReviewCategories({ id, body }: RestInput<'setReviewCategories'>) {
    const source = findItem(documents, (item) => item.doc_id === id, '复习资料')
    source.categories = [...new Set(body.categories)]
    return null
  },
  deleteReviewCard(id: string) {
    const card = cardById(id)
    reviewCards.splice(reviewCards.indexOf(card), 1)
    for (let index = reviewRecords.length - 1; index >= 0; index--) {
      if (reviewRecords[index].card_id === id) reviewRecords.splice(index, 1)
    }
    return null
  },
  uploadReviewSource() { return invalid('导入复习资料需要连接后端服务') },
  retryReviewSource() { return invalid('重试生成需要连接后端服务') },
  reviewPoints() { return [] },
  reviewExcerpt() { return invalid('原文片段不存在') },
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
  rateCard({ id, body: { rating, round_id } }: RestInput<'rateCard'>): ReviewSchedule {
    if (!Object.hasOwn(daysForRating, rating)) invalid('评分无效')
    const card = cardById(id)
    consume(round_id, id)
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
    if (body.mastery_state === 'mastered') consume(body.round_id, id)
    if (body.question !== undefined) card.question = body.question.trim()
    if (body.answer !== undefined) card.answer = body.answer.trim()
    if (body.tags !== undefined) card.tags = [...new Set(body.tags.map((tag) => tag.trim()).filter(Boolean))]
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
        reviewed_count: new Set(reviewRecords.filter(({ reviewed_at }) => Date.parse(reviewed_at) >= startOfDay).map(({ card_id }) => card_id)).size,
        due_count: dueReviewCount(),
      },
    }
  },
}
