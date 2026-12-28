import { computed, onUnmounted, ref, shallowRef } from 'vue'
import { request } from '../../api'
import type { RealtimeEvents } from '../../types/events'
import type { KnowledgeDocument } from '../../types/knowledge'
import { explain } from './presentation'

export function useKnowledgeDocuments() {
  const documents = shallowRef<KnowledgeDocument[]>([])
  const selected = ref<string[]>([])
  const error = ref('')
  const loading = ref(false)
  let current: AbortController | undefined

  const readyIds = computed(() => new Set(documents.value.filter(({ status }) => status === 'ready').map(({ id }) => id)))
  const scopeUnavailable = computed(() => selected.value.some(id => !readyIds.value.has(id)))

  async function load() {
    current?.abort()
    const controller = new AbortController()
    current = controller
    loading.value = true
    error.value = ''
    try {
      const value = await request('listDocuments', undefined, { signal: controller.signal })
      if (!controller.signal.aborted) {
        documents.value = value
      }
    } catch (problem) {
      if (!controller.signal.aborted) error.value = explain(problem, '文档加载失败')
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  }

  function toggle(id: string) {
    if (selected.value.includes(id)) selected.value = selected.value.filter((value) => value !== id)
    else if (readyIds.value.has(id)) selected.value = [...selected.value, id]
  }

  function setSelected(ids: string[], checked: boolean) {
    const affected = new Set(ids.filter(id => readyIds.value.has(id)))
    selected.value = checked
      ? [...new Set([...selected.value, ...affected])]
      : selected.value.filter(id => !affected.has(id))
  }

  function applyStatus(event: RealtimeEvents['kb.doc.status']) {
    // Re-read the full document because the event only carries status and chunk count.
    documents.value = documents.value.map(doc => doc.id === event.doc_id
      ? { ...doc, status: event.status, chunk_count: event.chunk_count } : doc)
    void load()
  }

  onUnmounted(() => current?.abort())

  return { scopeUnavailable, documents, selected, error, loading, load, toggle, setSelected, applyStatus }
}
