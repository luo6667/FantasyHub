import { computed, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ApiError, request } from '../../api'
import { queryText } from '../../router/query'
import { useWorkbenchEvents } from '../../stores/useWorkbenchEvents'
import type { Recommendation, ReportIssue, WeeklyReport } from '../../types/reports'
import { isCurrentIssue, reportError } from './presentation'

export function useReports() {
  const route = useRoute()
  const issues = shallowRef<ReportIssue[]>([])
  const report = shallowRef<WeeklyReport>()
  const selectedKey = ref(queryText(route.query.issue))
  const loading = ref(false)
  const loadError = ref('')
  const historyError = ref('')
  const submitting = ref(false)
  const awaitingReport = ref(false)
  const generationError = ref('')
  const saving = reactive(new Set<string>())
  const saved = reactive(new Set<string>())
  const lifetime = new AbortController()
  let reportRequest: AbortController | undefined
  let historyRequest: AbortController | undefined

  const currentIssue = computed(() => issues.value.find(isCurrentIssue))
  const generating = computed(() => submitting.value || awaitingReport.value ||
    currentIssue.value?.status === 'generating' ||
    (report.value?.status === 'generating' && isCurrentIssue(report.value)))
  const recommendations = computed(() => (report.value?.recommendations ?? []).map((item) =>
    saved.has(item.url) ? { ...item, is_bookmarked: true } : item))

  async function loadIssues() {
    historyRequest?.abort()
    const controller = new AbortController()
    historyRequest = controller
    historyError.value = ''
    try {
      const value = await request('listReports', undefined, { signal: controller.signal })
      if (!controller.signal.aborted) issues.value = [...value].sort((first, second) => second.issue_key.localeCompare(first.issue_key))
    } catch (error) {
      if (!controller.signal.aborted) historyError.value = reportError(error, '往期周报加载失败')
    }
  }

  async function loadReport(key = selectedKey.value) {
    if (lifetime.signal.aborted) return
    reportRequest?.abort()
    const controller = new AbortController()
    reportRequest = controller
    loading.value = true
    loadError.value = ''
    try {
      const next = key
        ? await request('getReport', key, { signal: controller.signal })
        : await request('latestReport', undefined, { signal: controller.signal })
      if (controller.signal.aborted) return
      report.value = next
    } catch (error) {
      if (controller.signal.aborted) return
      if (error instanceof ApiError && error.code === 40401 && !key) report.value = undefined
      else loadError.value = reportError(error, '周报加载失败')
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  }

  function select(key: string) {
    if (report.value?.issue_key !== key || !key) report.value = undefined
    selectedKey.value = key
    void loadReport(key)
  }

  async function refresh() {
    await Promise.all([loadIssues(), loadReport()])
    if (currentIssue.value && currentIssue.value.status !== 'generating') awaitingReport.value = false
  }

  async function generate() {
    if (generating.value) return
    submitting.value = true
    awaitingReport.value = true
    generationError.value = ''
    try {
      await request('generateReport', undefined, { signal: lifetime.signal })
      if (lifetime.signal.aborted) return
      selectedKey.value = ''
      await Promise.all([loadIssues(), loadReport()])
    } catch (error) {
      if (!lifetime.signal.aborted) {
        awaitingReport.value = false
        generationError.value = reportError(error, '周报任务提交失败')
      }
    } finally {
      submitting.value = false
    }
  }

  async function bookmark(item: Recommendation) {
    if (saving.has(item.url) || saved.has(item.url) || item.is_bookmarked) return
    saving.add(item.url)
    try {
      await request('bookmarkRecommendation', {
        title: item.title, url: item.url, purpose: 'reference', tags: item.tags,
      }, { signal: lifetime.signal })
      if (!lifetime.signal.aborted) saved.add(item.url)
    } finally {
      saving.delete(item.url)
    }
  }

  watch(() => route.query.issue, (value) => select(queryText(value)))
  useWorkbenchEvents((event) => {
    if (event.type !== 'report.ready' && event.type !== 'report.failed') return
    if (awaitingReport.value || !selectedKey.value || selectedKey.value === event.data.issue_key) void refresh()
    else void loadIssues()
  })
  onMounted(() => { void refresh() })

  onUnmounted(() => {
    lifetime.abort()
    historyRequest?.abort()
    reportRequest?.abort()
  })

  return {
    report, issues, loading, loadError, historyError, generating, generationError,
    saving, recommendations, select, refresh, loadIssues, generate, bookmark,
  }
}
