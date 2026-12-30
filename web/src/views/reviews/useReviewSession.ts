import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ApiError, request } from '../../api'
import { queryText } from '../../router/query'
import { useWorkbenchEvents } from '../../stores/useWorkbenchEvents'
import { useWorkbenchStore } from '../../stores/workbench'
import type { EditReviewCard, ReviewCard, ReviewCategory, ReviewFilter, ReviewOrder, ReviewRating, ReviewRound, ReviewSource, ReviewStats } from '../../types/reviews'
import { errorText, ratingLabels, reviewFilters } from './presentation'

type Direction = 'next' | 'previous'
type Prefetch = { cursor: number; batch: Promise<ReviewRound | undefined> }

export function useReviewSession() {
  const route = useRoute()
  const workbench = useWorkbenchStore()
  const routeSource = () => queryText(route.query.focus) ?? ''
  const routeFilter = () => reviewFilters.find((item) => item === queryText(route.query.filter)) ?? 'all'
  const sourceId = ref(routeSource())
  const source = shallowRef<ReviewSource>()
  const stats = shallowRef<ReviewStats>()
  const filter = ref<ReviewFilter>(routeFilter())
  const categories = ref<ReviewCategory[]>([])
  const order = ref<ReviewOrder>('normal')
  const query = ref('')
  const term = ref('')
  const sourceRevision = ref(0)
  const batch = shallowRef<ReviewRound>()
  const index = ref(0)
  const flipped = ref(false)
  const loading = ref(true)
  const busy = ref(false)
  const error = ref('')
  const metaError = ref('')
  const actionError = ref('')
  const notice = ref('')
  const lifetime = new AbortController()
  let queueRequest = new AbortController()
  let metaRequest: AbortController | undefined
  let prefetched: Partial<Record<Direction, Prefetch>> = {}

  watch(() => query.value.trim(), (next, _old, onCleanup) => {
    if (loading.value) {
      invalidateBatchRequests()
      loading.value = false
    }
    const apply = () => {
      if (term.value === next) { void reloadBatch(); return }
      term.value = next
    }
    if (!next) { apply(); return }
    const timer = setTimeout(apply, 500)
    onCleanup(() => clearTimeout(timer))
  })
  const current = computed(() => batch.value?.items[index.value])
  const totalCards = computed(() => batch.value?.available ?? 0)
  const remaining = computed(() => batch.value?.total ?? 0)
  const completed = computed(() => batch.value?.completed ?? 0)

  function invalidateBatchRequests() {
    queueRequest.abort()
    queueRequest = new AbortController()
    prefetched = {}
    return queueRequest.signal
  }

  async function loadMeta() {
    metaRequest?.abort()
    const controller = new AbortController()
    metaRequest = controller
    const id = sourceId.value
    const [overview, selected] = await Promise.allSettled([
      request('reviewStats', undefined, { signal: controller.signal }),
      id ? request('reviewSource', id, { signal: controller.signal }) : Promise.resolve(undefined),
    ])
    if (controller.signal.aborted || sourceId.value !== id) return
    metaError.value = ''
    if (overview.status === 'fulfilled') {
      stats.value = overview.value
      workbench.setDueCount(overview.value.today_progress.due_count)
    } else {
      metaError.value = errorText(overview.reason, '复习统计加载失败')
    }
    if (selected.status === 'fulfilled') {
      source.value = selected.value
    } else if (selected.reason instanceof ApiError && selected.reason.status === 404) {
      sourceId.value = ''
    } else {
      metaError.value ||= errorText(selected.reason, '复习来源加载失败')
    }
  }

  function selectBatch(result: ReviewRound, direction: Direction, position?: number) {
    prefetched = {}
    batch.value = result
    const selected = result.items.findIndex((item) => item.position === position)
    index.value = selected >= 0 ? selected : direction === 'previous' ? Math.max(0, result.items.length - 1) : 0
  }

  function readBatch(round: string, cursor: number, direction: Direction, signal: AbortSignal) {
    return request('reviewRound', { round_id: round, cursor, direction }, { signal })
  }

  async function start() {
    const signal = invalidateBatchRequests()
    loading.value = true
    batch.value = undefined
    error.value = ''
    notice.value = ''
    actionError.value = ''
    try {
      const result = await request('reviewRound', {
        doc_id: sourceId.value || undefined, filter: filter.value, categories: categories.value, order: order.value, q: term.value || undefined,
      }, { signal })
      if (!signal.aborted) selectBatch(result, 'next')
    } catch (problem) {
      if (!signal.aborted) error.value = errorText(problem, '复习队列加载失败')
    } finally {
      if (!signal.aborted) loading.value = false
    }
  }

  async function reloadBatch(position = current.value?.position ?? 0, keep = true) {
    const round = batch.value?.round_id
    if (!round) {
      if (!loading.value || error.value) await start()
      return
    }
    const signal = invalidateBatchRequests()
    loading.value = true
    error.value = ''
    try {
      let result = await readBatch(round, Math.max(0, position - (keep ? 1 : 0)), 'next', signal)
      if (!result.items.length && result.total) result = await readBatch(round, 0, 'next', signal)
      if (!signal.aborted) selectBatch(result, 'next', keep ? position : undefined)
    } catch (problem) {
      if (!signal.aborted && problem instanceof ApiError && problem.status === 404) {
        await start()
      } else if (!signal.aborted) {
        error.value = errorText(problem, '复习队列加载失败')
      }
    } finally {
      if (!signal.aborted) loading.value = false
    }
  }

  async function refresh() {
    sourceRevision.value++
    await Promise.all([reloadBatch(), loadMeta()])
  }

  watch([sourceId, filter, term, categories, order], () => { void start() }, { immediate: true })
  watch(sourceId, () => { source.value = undefined; void loadMeta() }, { immediate: true })
  watch(routeSource, (value) => { sourceId.value = value })
  watch(routeFilter, (value) => { filter.value = value })
  watch(() => current.value?.id, () => { flipped.value = false })

  function edge(direction: Direction, page: ReviewRound) {
    return direction === 'next'
      ? (page.after ? page.items.at(-1)?.position ?? 0 : 0)
      : (page.before ? page.items[0]?.position ?? 0 : 0)
  }

  watch([batch, index, loading], () => {
    const page = batch.value
    if (!page || loading.value || page.total <= page.items.length) return
    for (const direction of ['previous', 'next'] as const) {
      const distance = direction === 'next' ? page.items.length - index.value - 1 : index.value
      const cursor = edge(direction, page)
      if (distance > 3 || !cursor || prefetched[direction]?.cursor === cursor) continue
      prefetched[direction] = { cursor, batch: readBatch(page.round_id, cursor, direction, queueRequest.signal).catch(() => undefined) }
    }
  })

  async function move(step: 1 | -1) {
    const page = batch.value
    if (!page || loading.value || busy.value || page.total < 2) return
    const next = index.value + step
    actionError.value = ''
    if (next >= 0 && next < page.items.length) {
      index.value = next
      return
    }
    if (page.total === page.items.length) {
      index.value = step === 1 ? 0 : page.items.length - 1
      return
    }
    const direction = step === 1 ? 'next' : 'previous'
    const cursor = edge(direction, page)
    const signal = queueRequest.signal
    loading.value = true
    try {
      let result = prefetched[direction]?.cursor === cursor ? await prefetched[direction]?.batch : undefined
      result ??= await readBatch(page.round_id, cursor, direction, signal)
      if (!result.items.length && result.total) result = await readBatch(page.round_id, 0, direction, signal)
      if (!signal.aborted) {
        selectBatch(result, direction)
        error.value = ''
      }
    } catch (problem) {
      if (!signal.aborted) error.value = errorText(problem, '复习队列加载失败')
    } finally {
      if (!signal.aborted) loading.value = false
    }
  }

  async function syncAfterMutation(position?: number, consumed = false) {
    sourceRevision.value++
    await Promise.all([reloadBatch(position, !consumed), loadMeta()])
  }

  async function rate(rating: ReviewRating) {
    const card = current.value
    const round = batch.value?.round_id
    if (!card || !round || !flipped.value || busy.value || loading.value) return false
    busy.value = true
    actionError.value = ''
    try {
      const { interval_days } = await request('rateCard', { id: card.id, body: { rating, round_id: round } }, { signal: lifetime.signal })
      if (lifetime.signal.aborted) return false
      if (batch.value?.round_id === round) {
        notice.value = '已记录「' + ratingLabels[rating] + '」 · ' + interval_days + ' 天后复习'
        await syncAfterMutation(card.position, true)
      } else {
        sourceRevision.value++
        await loadMeta()
      }
      return true
    } catch (problem) {
      if (!lifetime.signal.aborted) {
        if (problem instanceof ApiError && (problem.status === 404 || problem.status === 409)) await refresh()
        actionError.value = errorText(problem, '保存评分失败')
      }
      return false
    } finally {
      busy.value = false
    }
  }

  async function edit(card: ReviewCard, changes: EditReviewCard) {
    if (busy.value) return
    const active = current.value?.id === card.id ? current.value : undefined
    const round = changes.mastery_state === 'mastered' && active ? batch.value?.round_id : undefined
    busy.value = true
    actionError.value = ''
    try {
      await request('editCard', { id: card.id, body: { ...changes, round_id: round } }, { signal: lifetime.signal })
      if (lifetime.signal.aborted) return
      if (changes.mastery_state === 'mastered') notice.value = '已标记为掌握'
      await syncAfterMutation(active?.position, Boolean(round))
    } finally {
      busy.value = false
    }
  }

  async function removeCard(card: ReviewCard) {
    busy.value = true
    try {
      const position = current.value?.position
      await request('deleteReviewCard', card.id, { signal: lifetime.signal })
      if (!lifetime.signal.aborted) await syncAfterMutation(position)
    } finally {
      busy.value = false
    }
  }

  useWorkbenchEvents((event) => {
    if (event.type !== 'review.source.status') return
    if (!loading.value && !remaining.value && !completed.value) {
      sourceRevision.value++
      void Promise.all([start(), loadMeta()])
    } else {
      void refresh()
    }
  })

  onUnmounted(() => {
    lifetime.abort()
    queueRequest.abort()
    metaRequest?.abort()
  })

  return {
    sourceRevision, totalCards, stats, sourceId, source, filter, query, categories, order,
    remaining, current, flipped, completed, loading, busy,
    error, metaError, actionError, notice, refresh, rate, edit, removeCard, move, restart: start,
  }
}
