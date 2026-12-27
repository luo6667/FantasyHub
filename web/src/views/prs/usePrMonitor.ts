import { computed, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { request } from '../../api'
import { queryText } from '../../router/query'
import { useWorkbenchEvents } from '../../stores/useWorkbenchEvents'
import { useWorkbenchStore } from '../../stores/workbench'
import type { PrFilter, PrOverview, PullRequest } from '../../types/prs'
import { prError } from './presentation'

export function usePrMonitor() {
  const route = useRoute()
  const workbench = useWorkbenchStore()
  const rows = shallowRef<PullRequest[]>([])
  const overview = shallowRef<PrOverview>()
  const filter = ref<PrFilter>('all')
  const search = ref(queryText(route.query.q))
  const order = ref<'newest' | 'oldest'>('newest')
  const loading = ref(true)
  const listError = ref('')
  const overviewError = ref('')
  const syncError = ref('')
  const submitting = ref(false)
  const waitingForSync = ref(false)
  const syncedAt = ref('')
  const acknowledging = reactive(new Set<string>())
  const lifetime = new AbortController()
  let listRequest: AbortController | undefined
  let overviewRequest: AbortController | undefined
  let debounce: ReturnType<typeof setTimeout> | undefined
  let activeJobs: number | undefined
  let syncBaseline = ''
  let completionCheck: AbortController | undefined

  const term = computed(() => search.value.trim().replace(/^#(?=\d+$)/, ''))
  const syncing = computed(() => submitting.value || waitingForSync.value)
  const orderedRows = computed(() => order.value === 'newest' ? rows.value : [...rows.value].reverse())

  function rememberTimestamp(items: PullRequest[]) {
    for (const { synced_at } of items) {
      if (Date.parse(synced_at) > (Date.parse(syncedAt.value) || 0)) syncedAt.value = synced_at
    }
  }

  async function loadRows(keep = false) {
    clearTimeout(debounce)
    listRequest?.abort()
    const controller = new AbortController()
    listRequest = controller
    loading.value = true
    listError.value = ''
    if (!keep) rows.value = []
    try {
      const list = await request('listPrs', { filter: filter.value, q: term.value || undefined, sort: 'updated_at' }, { signal: controller.signal })
      if (!controller.signal.aborted) {
        rows.value = list
        rememberTimestamp(list)
      }
    } catch (error) {
      if (!controller.signal.aborted) listError.value = prError(error, 'PR 加载失败')
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  }

  async function loadOverview() {
    overviewRequest?.abort()
    const controller = new AbortController()
    overviewRequest = controller
    overviewError.value = ''
    try {
      const summary = await request('prOverview', undefined, { signal: controller.signal })
      if (!controller.signal.aborted) {
        overview.value = summary
        workbench.setPrOverview(summary)
        rememberTimestamp(summary.feedback)
      }
    } catch (error) {
      if (!controller.signal.aborted) overviewError.value = prError(error, 'PR 概览加载失败')
    }
  }

  async function refresh() {
    if (!lifetime.signal.aborted) await Promise.all([loadRows(true), loadOverview()])
  }

  function choose(value: PrFilter, clearSearch = false) {
    if (clearSearch) search.value = ''
    filter.value = value
  }

  watch([filter, term], ([nextFilter, nextTerm], [previousFilter]) => {
    clearTimeout(debounce)
    listRequest?.abort()
    rows.value = []
    listError.value = ''
    loading.value = true
    if (nextFilter === previousFilter && nextTerm) debounce = setTimeout(() => { void loadRows() }, 145)
    else void loadRows()
  }, { flush: 'sync' })

  watch(() => [route.query.q, route.query.focus], () => {
    filter.value = 'all'
    search.value = queryText(route.query.q)
  })

  async function checkSync(jobs?: number) {
    syncError.value = ''
    completionCheck?.abort()
    const controller = new AbortController()
    completionCheck = controller
    try {
      const status = jobs ?? (await request('syncStatus', undefined, { signal: controller.signal })).active_jobs
      await refresh()
      if (controller.signal.aborted || !waitingForSync.value) return
      const advanced = Boolean(syncedAt.value) && (Date.parse(syncedAt.value) > (Date.parse(syncBaseline) || 0))
      if (status === 0 || advanced) waitingForSync.value = false
    } catch (error) {
      if (!controller.signal.aborted) syncError.value = prError(error, '同步进度加载失败')
    }
  }

  async function sync() {
    if (syncing.value) return
    syncBaseline = syncedAt.value
    syncError.value = ''
    submitting.value = true
    try {
      await request('syncPrs', undefined, { signal: lifetime.signal })
      if (!lifetime.signal.aborted) {
        waitingForSync.value = true
        await checkSync()
      }
    } catch (error) {
      if (!lifetime.signal.aborted) syncError.value = prError(error, 'PR 同步任务提交失败')
    } finally {
      submitting.value = false
    }
  }

  async function acknowledge(pr: PullRequest) {
    if (acknowledging.has(pr.id)) return
    acknowledging.add(pr.id)
    try {
      const updated = await request('ackPr', pr.id, { signal: lifetime.signal })
      if (lifetime.signal.aborted) return
      workbench.acknowledgePr(updated.id)

      listRequest?.abort()
      overviewRequest?.abort()
      rows.value = filter.value === 'has_feedback'
        ? rows.value.filter(({ id }) => id !== updated.id)
        : rows.value.map((item) => item.id === updated.id ? updated : item)

      const previous = overview.value
      if (previous?.feedback.some(({ id }) => id === updated.id)) {
        overview.value = {
          ...previous,
          feedback: previous.feedback.filter(({ id }) => id !== updated.id),
          counts: { ...previous.counts, has_feedback: Math.max(0, previous.counts.has_feedback - 1) },
        }
      }
      await refresh()
    } finally {
      acknowledging.delete(pr.id)
    }
  }

  useWorkbenchEvents((event) => {
    if (event.type === 'pr.feedback') {
      if (waitingForSync.value) void checkSync(activeJobs)
      else void refresh()
    }
    if (event.type === 'sync.status') {
      const count = event.data.active_jobs
      const ended = count === 0 || (activeJobs !== undefined && count < activeJobs)
      activeJobs = count
      if (ended) {
        if (waitingForSync.value) void checkSync(count)
        else void refresh()
      }
    }
  })
  onMounted(() => { void refresh() })

  onUnmounted(() => {
    lifetime.abort()
    clearTimeout(debounce)
    listRequest?.abort()
    overviewRequest?.abort()
    completionCheck?.abort()
  })

  return {
    overview, filter, search, order, orderedRows, loading, listError, overviewError,
    syncError, syncing, syncedAt, acknowledging, choose, refresh, sync, checkSync, acknowledge,
  }
}
