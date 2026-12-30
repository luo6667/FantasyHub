import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useServerPage } from '../../composables/useServerPage'
import { useRoute } from 'vue-router'
import { request } from '../../api'
import { queryText } from '../../router/query'
import { useWorkbenchEvents } from '../../stores/useWorkbenchEvents'
import type { Bookmark, BookmarkGroups, Purpose } from '../../types/bookmarks'
import { errorMessage } from './catalog'

export function useBookmarks() {
  const route = useRoute()
  const groups = shallowRef<BookmarkGroups>()
  const activePurpose = ref<Purpose | 'all'>('all')
  const search = ref(queryText(route.query.q))
  const loading = ref(true)
  const loadError = ref('')
  let refreshRequest: AbortController | undefined

  const query = computed(() => search.value.trim())
  const usesGroupPreviews = computed(() => activePurpose.value === 'all' && !query.value && !queryText(route.query.focus))
  const categories = computed(() => groups.value?.groups ?? [])

  const { rows: filtered, page, pages, loading: filtering, error, reload: reloadFiltered } = useServerPage(
    (params, signal) => request('bookmarkPage', { ...params, purpose: activePurpose.value === 'all' ? undefined : activePurpose.value, sort: 'updated_at' }, { signal }),
    { size: 24, ready: () => !usesGroupPreviews.value, query: () => query.value, filters: () => activePurpose.value, focus: () => queryText(route.query.focus) },
  )
  const filterError = computed(() => error.value ? errorMessage(error.value, '收藏筛选失败') : '')

  const visibleGroups = computed(() => {
    if (usesGroupPreviews.value) {
      return categories.value
    }
    const matching = new Map<Purpose, Bookmark[]>()
    for (const item of filtered.value) {
      const items = matching.get(item.purpose) ?? []
      items.push(item)
      matching.set(item.purpose, items)
    }
    return categories.value.flatMap((category) => {
      if (activePurpose.value !== 'all' && activePurpose.value !== category.purpose) return []
      const items = matching.get(category.purpose) ?? []
      if (!items.length && (query.value || activePurpose.value !== 'all')) return []
      return {
        ...category,
        count: items.length,
        items,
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
    try {
      const value = await request('bookmarkGroups', undefined, { signal })
      if (signal.aborted) return
      groups.value = value
      if (activePurpose.value !== 'all' && !value.groups.some(({ purpose }) => purpose === activePurpose.value)) {
        activePurpose.value = 'all'
      }
    } catch (error) {
      if (!signal.aborted) loadError.value = errorMessage(error, '收藏加载失败')
    } finally {
      if (!signal.aborted) loading.value = false
    }
  }

  async function refresh() {
    await Promise.all([reloadGroups(), reloadFiltered()])
  }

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
  })

  return {
    groups, categories, activePurpose, search, visibleGroups, query, page, pages,
    loading, filtering, loadError, filterError, refresh,
  }
}
