import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { request } from '../../api'
import { queryText } from '../../router/query'
import { useWorkbenchEvents } from '../../stores/useWorkbenchEvents'
import { useWorkbenchStore } from '../../stores/workbench'
import type { EditReviewCard, ReviewCard, ReviewCategory, ReviewFilter, ReviewOrder, ReviewRating, ReviewSource, ReviewStats } from '../../types/reviews'
import { errorText, ratingLabels, reviewFilters, sourceCardCount } from './presentation'

export function useReviewSession() {
  const route = useRoute()
  const workbench = useWorkbenchStore()
  const sources = shallowRef<ReviewSource[]>([])
  const stats = shallowRef<ReviewStats>()
  const queue = shallowRef<ReviewCard[]>([])
  const routeSource = () => queryText(route.query.focus) ?? ''
  const sourceId = ref(routeSource())
  const routeFilter = () => reviewFilters.find((item) => item === queryText(route.query.filter)) ?? 'all'
  const filter = ref<ReviewFilter>(routeFilter())
  const query = ref('')
  const categories = ref<ReviewCategory[]>([])
  const order = ref<ReviewOrder>('normal')
  const randomKeys = shallowRef(new Map<string, number>())
  const cardId = ref('')
  const flipped = ref(false)
  const loading = ref(true)
  const busy = ref(false)
  const error = ref('')
  const metaError = ref('')
  const actionError = ref('')
  const notice = ref('')
  const lifetime = new AbortController()
  const sessions = new Map<string, Map<string, ReviewCard>>()
  const done = shallowRef(new Map<string, ReviewCard>())
  let queueRequest: AbortController | undefined
  let metaRequest: AbortController | undefined

  const term = ref('')
  const sourceRevision = ref(0)
  watch(query, (value, _old, onCleanup) => {
    const next = value.trim().toLowerCase()
    if (!next) { term.value = ''; return }
    const timer = setTimeout(() => { term.value = next }, 500)
    onCleanup(() => clearTimeout(timer))
  })
  const scope = computed(() => JSON.stringify([sourceId.value, filter.value]))
  const source = computed(() => sources.value.find(({ doc_id }) => doc_id === sourceId.value))
  const sourceIndex = computed(() => new Map(sources.value.map((item) => [item.doc_id, item])))

  function matchesCategories(item?: ReviewSource) {
    return !categories.value.length || categories.value.some((category) => item?.categories?.includes(category))
  }

  function updateRandomKeys(reshuffle = false) {
    const keys = reshuffle ? new Map<string, number>() : new Map(randomKeys.value)
    for (const card of queue.value) {
      if (!keys.has(card.id)) keys.set(card.id, Math.random())
    }
    randomKeys.value = keys
  }

  function matches(card: ReviewCard) {
    const sourceItem = sourceIndex.value.get(card.doc_id)
    return matchesCategories(sourceItem) && (!term.value ||
      [sourceItem?.title ?? '', card.question, card.answer, ...card.tags].some((part) => part.toLowerCase().includes(term.value)))
  }

  const queueMatches = computed(() => {
    const cards = queue.value.filter(matches)
    if (order.value === 'random') {
      const keys = randomKeys.value
      cards.sort((a, b) => (keys.get(a.id) ?? 0) - (keys.get(b.id) ?? 0))
    }
    return cards
  })
  const filteredSources = computed(() =>
    sources.value.filter((item) => matchesCategories(item) && (filter.value === 'all' || sourceCardCount(item, filter.value) > 0)),
  )
  const totalCards = computed(() => filteredSources.value.reduce((sum, item) => sum + sourceCardCount(item, filter.value), 0))
  const remaining = computed(() => queueMatches.value.filter(({ id }) => !done.value.has(id)))
  const current = computed(() => remaining.value.find(({ id }) => id === cardId.value) ?? remaining.value[0])
  const currentSource = computed(() => sources.value.find(({ doc_id }) => doc_id === current.value?.doc_id))
  const completed = computed(() => Array.from(done.value.values()).filter(matches).length)

  async function loadQueue(keep = false) {
    queueRequest?.abort()
    const controller = new AbortController()
    queueRequest = controller
    error.value = ''
    loading.value = true
    if (!keep) queue.value = []
    try {
      const result = await request('reviewQueue', { doc_id: sourceId.value || undefined, filter: filter.value, q: term.value || undefined }, { signal: controller.signal })
      if (!controller.signal.aborted) queue.value = result
    } catch (problem) {
      if (!controller.signal.aborted) error.value = errorText(problem, '复习队列加载失败')
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  }

  async function loadMeta() {
    metaRequest?.abort()
    const controller = new AbortController()
    metaRequest = controller
    metaError.value = ''
    const [newSources, newStats] = await Promise.allSettled([
      request('reviewSources', undefined, { signal: controller.signal }),
      request('reviewStats', undefined, { signal: controller.signal }),
    ])
    if (controller.signal.aborted) return
    if (newSources.status === 'fulfilled') {
      const active = new Set(newSources.value.map(({ doc_id }) => doc_id))
      for (const cards of sessions.values()) {
        for (const [id, card] of cards) if (!active.has(card.doc_id)) cards.delete(id)
      }
      done.value = new Map(sessions.get(scope.value))
      sources.value = newSources.value
      if (sourceId.value && !active.has(sourceId.value)) sourceId.value = ''
    } else {
      metaError.value = errorText(newSources.reason, '复习来源加载失败')
    }
    if (newStats.status === 'fulfilled') {
      stats.value = newStats.value
      workbench.setDueCount(newStats.value.today_progress.due_count)
    }
    else metaError.value ||= errorText(newStats.reason, '复习统计加载失败')
  }

  async function refresh() {
    sourceRevision.value++
    if (!lifetime.signal.aborted) await Promise.all([loadQueue(true), loadMeta()])
  }

  watch(term, () => { void loadQueue() })
  watch(scope, (key) => {
    done.value = sessions.get(key) ?? new Map()
    cardId.value = ''
    flipped.value = false
    notice.value = ''
    actionError.value = ''
    void loadQueue()
  }, { flush: 'sync' })
  watch([filteredSources, sourceId], ([available, selected]) => {
    if ((filter.value !== 'all' || categories.value.length) && selected && sources.value.length &&
      !available.some(({ doc_id }) => doc_id === selected)) {
      sourceId.value = ''
    }
  })
  watch(queue, () => { if (order.value === 'random') updateRandomKeys() }, { flush: 'sync' })
  watch(order, (value) => {
    if (value === 'random') updateRandomKeys(true)
    cardId.value = ''
    flipped.value = false
  }, { flush: 'sync' })
  watch(routeSource, (value) => { sourceId.value = value })
  watch(routeFilter, (value) => { filter.value = value })

  watch(() => current.value?.id, () => { flipped.value = false }, { flush: 'sync' })

  function move(step: 1 | -1) {
    if (!current.value || busy.value || remaining.value.length < 2) return
    const index = remaining.value.findIndex(({ id }) => id === current.value?.id)
    cardId.value = remaining.value[(index + step + remaining.value.length) % remaining.value.length].id
    actionError.value = ''
  }

  function finish(card: ReviewCard, originalScope: string) {
    const completedCards = new Map(sessions.get(originalScope) ?? [])
    completedCards.set(card.id, card)
    sessions.set(originalScope, completedCards)
    if (scope.value !== originalScope) return

    const index = remaining.value.findIndex(({ id }) => id === card.id)
    cardId.value = (remaining.value[index + 1] ?? remaining.value.find(({ id }) => id !== card.id))?.id ?? ''
    done.value = completedCards
    flipped.value = false
  }

  async function rate(rating: ReviewRating) {
    const card = current.value
    if (!card || !flipped.value || busy.value || loading.value) return false

    const originalScope = scope.value
    busy.value = true
    actionError.value = ''
    try {
      const { interval_days } = await request('rateCard', { id: card.id, body: { rating } }, { signal: lifetime.signal })
      if (lifetime.signal.aborted) return false
      finish(card, originalScope)
      notice.value = '已记录「' + ratingLabels[rating] + '」 · ' + interval_days + ' 天后复习'
      void refresh()
      return true
    } catch (problem) {
      if (!lifetime.signal.aborted) actionError.value = errorText(problem, '保存评分失败')
      return false
    } finally {
      busy.value = false
    }
  }

  async function edit(card: ReviewCard, changes: EditReviewCard) {
    if (busy.value) return
    const originalScope = scope.value
    busy.value = true
    actionError.value = ''
    try {
      const updated = await request('editCard', { id: card.id, body: changes }, { signal: lifetime.signal })
      if (lifetime.signal.aborted) return
      if (changes.mastery_state === 'mastered') {
        finish(card, originalScope)
        notice.value = '已标记为掌握'
      }
      queue.value = queue.value.map((item) => item.id === updated.id ? updated : item)
      for (const reviewed of sessions.values()) {
        if (reviewed.has(updated.id)) reviewed.set(updated.id, updated)
      }
      done.value = new Map(sessions.get(scope.value))
      void refresh()
    } finally {
      busy.value = false
    }
  }

  async function removeCard(card: ReviewCard) {
    await request('deleteReviewCard', card.id, { signal: lifetime.signal })
    if (lifetime.signal.aborted) return
    for (const reviewed of sessions.values()) reviewed.delete(card.id)
    done.value = new Map(sessions.get(scope.value))
    queue.value = queue.value.filter(({ id }) => id !== card.id)
    await refresh()
  }

  function restart() {
    if (order.value === 'random') updateRandomKeys(true)
    sessions.delete(scope.value)
    done.value = new Map()
    cardId.value = ''
    notice.value = ''
    actionError.value = ''
    flipped.value = false
    void loadQueue()
  }

  onMounted(() => {
    void refresh()
  })
  useWorkbenchEvents((event) => {
    if (event.type === 'review.source.status') void refresh()
  })

  onUnmounted(() => {
    lifetime.abort()
    queueRequest?.abort()
    metaRequest?.abort()
  })

  return {
    sources, filteredSources, sourceRevision, totalCards, stats, sourceId, source, currentSource, filter, query, categories, order,
    remaining, current, flipped, completed, loading, busy,
    error, metaError, actionError, notice, refresh, rate, edit, removeCard, move, restart,
  }
}
