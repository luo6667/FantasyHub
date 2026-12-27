import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { request } from '../../api'
import { queryText } from '../../router/query'
import { useWorkbenchEvents } from '../../stores/useWorkbenchEvents'
import { useWorkbenchStore } from '../../stores/workbench'
import type { EditReviewCard, ReviewCard, ReviewFilter, ReviewRating, ReviewSource, ReviewStats } from '../../types/reviews'
import { errorText, ratingLabels, reviewFilters } from './presentation'

export function useReviewSession() {
  const route = useRoute()
  const workbench = useWorkbenchStore()
  const sources = shallowRef<ReviewSource[]>([])
  const stats = shallowRef<ReviewStats>()
  const queue = shallowRef<ReviewCard[]>([])
  const sourceId = ref('')
  const routeFilter = () => reviewFilters.find((item) => item === queryText(route.query.filter)) ?? 'all'
  const filter = ref<ReviewFilter>(routeFilter())
  const query = ref('')
  const cardId = ref('')
  const flipped = ref(false)
  const loading = ref(true)
  const busy = ref(false)
  const error = ref('')
  const metaError = ref('')
  const actionError = ref('')
  const notice = ref('')
  const seconds = ref(0)
  const lifetime = new AbortController()
  const sessions = new Map<string, Map<string, ReviewCard>>()
  const done = shallowRef(new Map<string, ReviewCard>())
  let queueRequest: AbortController | undefined
  let metaRequest: AbortController | undefined
  let timer: ReturnType<typeof setInterval> | undefined

  const term = computed(() => query.value.trim().toLowerCase())
  const scope = computed(() => JSON.stringify([sourceId.value, filter.value]))
  const source = computed(() => sources.value.find(({ doc_id }) => doc_id === sourceId.value))
  const sourceTitles = computed(() => new Map(sources.value.map(({ doc_id, title }) => [doc_id, title])))

  function matches(card: ReviewCard) {
    const title = sourceTitles.value.get(card.doc_id) ?? ''
    return !term.value || [title, card.question, card.answer, ...card.tags].some((part) => part.toLowerCase().includes(term.value))
  }

  const queueMatches = computed(() => queue.value.filter(matches))
  const visibleSources = computed(() => {
    if (!term.value) return sources.value
    const matchingSources = new Set(queueMatches.value.map(({ doc_id }) => doc_id))
    return sources.value.filter((item) => matchingSources.has(item.doc_id) || item.title.toLowerCase().includes(term.value))
  })
  const remaining = computed(() => queueMatches.value.filter(({ id }) => !done.value.has(id)))
  const current = computed(() => remaining.value.find(({ id }) => id === cardId.value) ?? remaining.value[0])
  const currentSource = computed(() => sources.value.find(({ doc_id }) => doc_id === current.value?.doc_id))
  const completed = computed(() => Array.from(done.value.values()).filter(matches).length)
  const total = computed(() => completed.value + remaining.value.length)
  const position = computed(() => completed.value + remaining.value.findIndex(({ id }) => id === current.value?.id) + 1)
  const elapsed = computed(() => [Math.floor(seconds.value / 60), seconds.value % 60].map((value) => String(value).padStart(2, '0')).join(':'))

  async function loadQueue(keep = false) {
    queueRequest?.abort()
    const controller = new AbortController()
    queueRequest = controller
    error.value = ''
    loading.value = true
    if (!keep) queue.value = []
    try {
      const result = await request('reviewQueue', { doc_id: sourceId.value || undefined, filter: filter.value }, { signal: controller.signal })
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
    if (newSources.status === 'fulfilled') sources.value = newSources.value
    else metaError.value = errorText(newSources.reason, '复习来源加载失败')
    if (newStats.status === 'fulfilled') {
      stats.value = newStats.value
      workbench.setDueCount(newStats.value.today_progress.due_count)
    }
    else metaError.value ||= errorText(newStats.reason, '复习统计加载失败')
  }

  async function refresh() {
    if (!lifetime.signal.aborted) await Promise.all([loadQueue(true), loadMeta()])
  }

  watch(scope, (key) => {
    done.value = sessions.get(key) ?? new Map()
    cardId.value = ''
    flipped.value = false
    notice.value = ''
    actionError.value = ''
    void loadQueue()
  }, { flush: 'sync' })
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
      void refresh()
    } finally {
      busy.value = false
    }
  }

  function restart() {
    sessions.delete(scope.value)
    done.value = new Map()
    cardId.value = ''
    notice.value = ''
    actionError.value = ''
    flipped.value = false
    void loadQueue()
  }

  onMounted(() => {
    const start = Date.now()
    timer = setInterval(() => { seconds.value = Math.floor((Date.now() - start) / 1000) }, 1000)
    void refresh()
  })
  useWorkbenchEvents((event) => {
    if (event.type === 'review.cards.ready' || event.type === 'kb.doc.status' && event.data.status === 'ready') void refresh()
  })

  onUnmounted(() => {
    lifetime.abort()
    queueRequest?.abort()
    metaRequest?.abort()
    clearInterval(timer)
  })

  return {
    sources, visibleSources, stats, sourceId, source, currentSource, filter, query,
    remaining, current, flipped, completed, total, position, elapsed, loading, busy,
    error, metaError, actionError, notice, refresh, rate, edit, move, restart,
  }
}
