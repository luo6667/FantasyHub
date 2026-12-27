import { defineStore } from 'pinia'
import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { connectRealtime, request } from '../api'
import type { RealtimeEvent } from '../types/events'
import type { PrOverview } from '../types/prs'
import type { SyncStatus } from '../types/system'

export interface WorkbenchAlert {
  key: string
  title: string
  detail?: string
  page: 'bookmarks' | 'knowledge' | 'reports' | 'prs' | 'reviews'
  query?: Record<string, string>
  tone: 'info' | 'success' | 'warning'
  unread: boolean
}

type EventListener = (event: RealtimeEvent) => void

export const useWorkbenchStore = defineStore('workbench', () => {
  const sync = shallowRef<SyncStatus>()
  const syncUnavailable = ref(false)
  const realtime = ref<'connecting' | 'connected' | 'disconnected'>('connecting')
  const prCount = ref(0)
  const dueCount = ref(0)
  const alerts = shallowRef<WorkbenchAlert[]>([])
  const unread = computed(() => alerts.value.filter((alert) => alert.unread).length)
  const listeners = new Set<EventListener>()
  const unreadPrIds = new Set<string>()
  const seenAlerts = new Set<string>()
  let latestSyncUpdate = 0
  let prUpdate = 0
  let lifetime: AbortController | undefined
  let refreshRequest: AbortController | undefined
  let connection: AbortController | undefined
  let reconnectTimer: ReturnType<typeof setTimeout> | undefined
  let cancelStartupWait: (() => void) | undefined

  function subscribe(listener: EventListener) {
    listeners.add(listener)
    return () => { listeners.delete(listener) }
  }

  function setPrOverview(overview: Pick<PrOverview, 'counts' | 'feedback'>) {
    prUpdate += 1
    prCount.value = overview.counts.has_feedback
    unreadPrIds.clear()
    for (const item of overview.feedback) unreadPrIds.add(item.id)
  }

  function acknowledgePr(id: string) {
    if (unreadPrIds.delete(id)) {
      prUpdate += 1
      prCount.value = Math.max(0, prCount.value - 1)
    }
  }

  function setDueCount(count: number) {
    dueCount.value = count
  }

  function markAlertsRead() {
    alerts.value = alerts.value.map((alert) => alert.unread ? { ...alert, unread: false } : alert)
  }

  function addAlert(alert: Omit<WorkbenchAlert, 'unread'>) {
    if (seenAlerts.has(alert.key)) return
    seenAlerts.add(alert.key)
    if (seenAlerts.size > 100) {
      const oldest = seenAlerts.values().next().value
      if (oldest) seenAlerts.delete(oldest)
    }
    alerts.value = [{ ...alert, unread: true }, ...alerts.value].slice(0, 20)
  }

  async function refreshSync() {
    if (lifetime?.signal.aborted) return
    refreshRequest?.abort()
    const controller = new AbortController()
    refreshRequest = controller
    const revision = latestSyncUpdate
    try {
      const result = await request('syncStatus', undefined, { signal: controller.signal })
      if (controller.signal.aborted) return
      if (revision === latestSyncUpdate || !sync.value) sync.value = result
      else sync.value = {
        ...sync.value, last_synced_at: result.last_synced_at, last_synced_human: result.last_synced_human,
      }
      syncUnavailable.value = false
    } catch {
      if (!controller.signal.aborted) syncUnavailable.value = true
    }
  }

  async function initialPrCount(signal: AbortSignal) {
    const revision = prUpdate
    try {
      const result = await request('prOverview', undefined, { signal })
      if (!signal.aborted && revision === prUpdate) setPrOverview(result)
    } catch {
      // The PR page refreshes its authoritative count when opened.
    }
  }

  function receive(event: RealtimeEvent) {
    switch (event.type) {
      case 'sync.status':
        latestSyncUpdate += 1
        sync.value = {
          last_synced_at: sync.value?.last_synced_at ?? null,
          last_synced_human: sync.value?.last_synced_human ?? '',
          ...event.data,
        }
        syncUnavailable.value = false
        if (event.data.active_jobs === 0) void refreshSync()
        break
      case 'pr.feedback':
        if (!unreadPrIds.has(event.data.pr_id)) {
          unreadPrIds.add(event.data.pr_id)
          prCount.value += 1
          prUpdate += 1
        }
        addAlert({
          key: event.type + event.data.pr_id + event.ts, title: 'PR 有新反馈', detail: event.data.title,
          page: 'prs', query: { focus: event.data.pr_id, q: event.data.title }, tone: 'warning',
        })
        break
      case 'review.due':
        setDueCount(event.data.due_count)
        if (event.data.due_count > 0) addAlert({
          key: event.type + event.ts.slice(0, 10), title: '今日有 ' + event.data.due_count + ' 张卡片待复习',
          page: 'reviews', query: { filter: 'due' }, tone: 'info',
        })
        break
      case 'bookmark.ready':
        addAlert({
          key: event.type + event.data.bookmark_id + event.ts,
          title: event.data.status === 'ready' ? '收藏整理完成' : '收藏整理失败',
          page: 'bookmarks', query: { focus: event.data.bookmark_id },
          tone: event.data.status === 'ready' ? 'success' : 'warning',
        })
        break
      case 'kb.doc.status':
        if (event.data.status === 'ready' || event.data.status === 'failed') addAlert({
          key: event.type + event.data.doc_id + event.ts,
          title: event.data.status === 'ready' ? '知识库文档已索引' : '知识库文档索引失败',
          page: 'knowledge', query: { focus: event.data.doc_id },
          tone: event.data.status === 'ready' ? 'success' : 'warning',
        })
        break
      case 'kb.review.ready':
        addAlert({
          key: event.type + event.data.message_id + event.ts, title: '回答评审已完成',
          page: 'knowledge', query: { conversation: event.data.conversation_id, message: event.data.message_id }, tone: 'success',
        })
        break
      case 'report.ready':
        addAlert({
          key: event.type + event.data.issue_key + event.ts, title: '热点周报已生成', detail: event.data.issue_key,
          page: 'reports', query: { issue: event.data.issue_key }, tone: 'success',
        })
        break
    }
    for (const listener of listeners) listener(event)
  }

  async function openRealtime() {
    if (!lifetime || lifetime.signal.aborted) return
    clearTimeout(reconnectTimer)
    connection?.abort()
    const controller = new AbortController()
    connection = controller
    const openingTimeout = setTimeout(() => controller.abort(), 5000)
    realtime.value = 'connecting'

    try {
      await connectRealtime(receive, {
        signal: controller.signal,
        onClose() {
          if (connection !== controller || controller.signal.aborted) return
          const hadConnected = realtime.value === 'connected'
          realtime.value = 'disconnected'
          if (hadConnected && !lifetime?.signal.aborted) {
            reconnectTimer = setTimeout(() => { void openRealtime() }, 1200)
          }
        },
      })
      if (!controller.signal.aborted && connection === controller) realtime.value = 'connected'
    } catch {
      if (connection === controller) realtime.value = 'disconnected'
    } finally {
      clearTimeout(openingTimeout)
    }
  }

  async function start() {
    if (lifetime && !lifetime.signal.aborted) return
    lifetime = new AbortController()
    const { signal } = lifetime
    void refreshSync()
    void initialPrCount(signal)

    const ready = openRealtime()
    const deadline = new Promise<void>((resolve) => {
      const timer = setTimeout(resolve, 1400)
      cancelStartupWait = () => { clearTimeout(timer); resolve() }
    })
    await Promise.race([ready, deadline])
    cancelStartupWait?.()
    cancelStartupWait = undefined
    if (signal.aborted) return
    try {
      const result = await request('catchUp', undefined, { signal })
      if (!signal.aborted) setDueCount(result.due_review_count)
    } catch {
      // Initial REST pages already surface their own connection and retry states.
    }
  }

  function stop() {
    lifetime?.abort()
    connection?.abort()
    refreshRequest?.abort()
    cancelStartupWait?.()
    clearTimeout(reconnectTimer)
  }

  onScopeDispose(stop)

  return {
    sync, syncUnavailable, realtime, prCount, dueCount, alerts, unread,
    start, stop, subscribe, refreshSync, openRealtime, setPrOverview, acknowledgePr, setDueCount, markAlertsRead,
  }
})
