import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ApiError, request } from '../../api'
import { queryText } from '../../router/query'
import { useWorkbenchEvents } from '../../stores/useWorkbenchEvents'
import { purposes } from '../../types/bookmarks'
import type { Bookmark, BookmarkDigest, BookmarkGroups, Purpose } from '../../types/bookmarks'
import { errorMessage } from './catalog'

export function useBookmarks() {
  const route = useRoute()
  const groups = shallowRef<BookmarkGroups>()
  const digest = shallowRef<BookmarkDigest>()
  const filtered = shallowRef<Bookmark[]>([])
  const activePurpose = ref<Purpose | 'all'>('all')
  const search = ref(queryText(route.query.q))
  const order = ref<'latest' | 'oldest'>('latest')
  const loading = ref(true)
  const filtering = ref(false)
  const loadError = ref('')
  const filterError = ref('')
  const digestError = ref('')
  let refreshRequest: AbortController | undefined
  let filterRequest: AbortController | undefined
  let debounce: ReturnType<typeof setTimeout> | undefined

  const query = computed(() => search.value.trim())
  const usesGroupPreviews = computed(() => activePurpose.value === 'all' && !query.value && order.value === 'latest')
  const purposeCounts = computed(() => new Map(groups.value?.groups.map(({ purpose, count }) => [purpose, count])))

  const visibleGroups = computed(() => {
    if (usesGroupPreviews.value) {
      return purposes.flatMap((purpose) => groups.value?.groups.find((group) => group.purpose === purpose) ?? [])
    }
    const matching = new Map<Purpose, Bookmark[]>()
    for (const item of filtered.value) {
      const items = matching.get(item.purpose) ?? []
      items.push(item)
      matching.set(item.purpose, items)
    }
    const selectedPurposes = activePurpose.value === 'all' ? purposes : [activePurpose.value]
    return selectedPurposes.flatMap((purpose) => {
      const items = matching.get(purpose) ?? []
      if (!items.length && (query.value || activePurpose.value !== 'all')) return []
      const metadata = groups.value?.groups.find((group) => group.purpose === purpose)
      return {
        purpose,
        count: items.length,
        ai_summary: metadata?.ai_summary ?? '',
        items: activePurpose.value === 'all' && !query.value ? items.slice(0, 3) : items,
      }
    })
  })

  async function reloadGroups() {
    refreshRequest?.abort()
    const controller = new AbortController()
    refreshRequest = controller
    const { signal } = controller
    loading.value = true
    loadError.value = ''
    digestError.value = ''

    const data = request('bookmarkGroups', undefined, { signal })
    const daily = request('bookmarkDigest', undefined, { signal })
    await Promise.allSettled([
      data.then((value) => {
        if (!signal.aborted) groups.value = value
      }, (error: unknown) => {
        if (!signal.aborted) loadError.value = errorMessage(error, '收藏加载失败')
      }).finally(() => {
        if (!signal.aborted) loading.value = false
      }),
      daily.then((value) => {
        if (!signal.aborted) digest.value = value
      }, (error: unknown) => {
        if (signal.aborted) return
        if (error instanceof ApiError && error.code === 40401) digest.value = undefined
        else digestError.value = errorMessage(error, '今日整理加载失败')
      }),
    ])
  }

  async function reloadFiltered(keepResults = false) {
    clearTimeout(debounce)
    filterRequest?.abort()
    filterError.value = ''
    if (!keepResults) filtered.value = []
    if (usesGroupPreviews.value) {
      filtering.value = false
      return
    }

    const controller = new AbortController()
    filterRequest = controller
    const { signal } = controller
    filtering.value = true
    try {
      const results = await request('listBookmarks', {
        purpose: activePurpose.value === 'all' ? undefined : activePurpose.value,
        q: query.value || undefined,
        sort: 'updated_at',
      }, { signal })
      if (signal.aborted) return
      filtered.value = [...results].sort((left, right) => {
        const difference = Date.parse(right.updated_at) - Date.parse(left.updated_at)
        return order.value === 'latest' ? difference : -difference
      })
    } catch (error) {
      if (!signal.aborted) filterError.value = errorMessage(error, '收藏筛选失败')
    } finally {
      if (!signal.aborted) filtering.value = false
    }
  }

  async function refresh() {
    await Promise.all([reloadGroups(), reloadFiltered(true)])
  }

  watch([activePurpose, query, order], ([, term], [, previousTerm]) => {
    clearTimeout(debounce)
    filterRequest?.abort()
    filtered.value = []
    filterError.value = ''
    if (term && term !== previousTerm) {
      filtering.value = true
      debounce = setTimeout(() => { void reloadFiltered() }, 150)
    } else {
      void reloadFiltered()
    }
  }, { flush: 'sync' })

  watch(() => [route.query.q, route.query.focus], () => {
    activePurpose.value = 'all'
    search.value = queryText(route.query.q)
  })

  useWorkbenchEvents((event) => {
    if (event.type === 'bookmark.ready') void refresh()
  })
  onMounted(() => { void refresh() })

  onUnmounted(() => {
    refreshRequest?.abort()
    filterRequest?.abort()
    clearTimeout(debounce)
  })

  return {
    groups, digest, activePurpose, search, order, visibleGroups, purposeCounts, query,
    loading, filtering, loadError, filterError, digestError, refresh,
  }
}
