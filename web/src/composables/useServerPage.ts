import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import type { ListPage, PageQuery } from '../types/rest'

export function useServerPage<T>(
  fetchPage: (query: PageQuery, signal: AbortSignal) => Promise<ListPage<T>>,
  options: { size?: number; ready?: () => boolean; filters?: () => unknown; query?: () => string; focus?: () => string; revision?: () => unknown } = {},
) {
  const rows = shallowRef<T[]>([])
  const total = ref(0)
  const page = ref(1)
  const loading = ref(false)
  const error = shallowRef<unknown>()
  const term = ref(options.query?.().trim() ?? '')
  const size = options.size ?? 30
  const pages = computed(() => Math.max(1, Math.ceil(total.value / size)))
  let controller: AbortController | undefined
  let focus = ''
  let syncing = false

  async function reload() {
    controller?.abort()
    if (options.ready && !options.ready()) {
      loading.value = false
      return
    }
    if (options.query && options.query().trim() !== term.value) return
    const request = new AbortController()
    controller = request
    loading.value = true
    error.value = undefined
    try {
      const result = await fetchPage({ page: page.value, page_size: size, q: term.value || undefined, focus: focus || undefined }, request.signal)
      if (request.signal.aborted) return
      focus = ''
      syncing = true
      page.value = result.page
      syncing = false
      total.value = result.total
      rows.value = result.items
    } catch (problem) {
      if (!request.signal.aborted) error.value = problem
    } finally {
      if (!request.signal.aborted) loading.value = false
    }
  }
  function firstPage() {
    if (page.value !== 1) page.value = 1
    else void reload()
  }
  watch(page, () => { if (!syncing) void reload() }, { flush: 'sync' })
  if (options.query) watch(() => options.query?.().trim() ?? '', (next, _old, onCleanup) => {
    controller?.abort()
    loading.value = false
    const apply = () => {
      term.value = next
      firstPage()
    }
    if (!next) apply()
    else {
      const timer = setTimeout(apply, 500)
      onCleanup(() => clearTimeout(timer))
    }
  })
  watch(() => [options.ready?.() ?? true, options.filters?.(), options.focus?.()], () => {
    focus = options.focus?.() ?? ''
    firstPage()
  }, { immediate: true })
  if (options.revision) watch(options.revision, () => { void reload() })
  onScopeDispose(() => controller?.abort())
  return { rows, total, page, pages, loading, error, reload }
}
