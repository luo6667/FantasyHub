<script setup lang="ts">
import { Bell, CircleAlert, CircleCheck, Moon, RefreshCw, Search, Sun } from '@lucide/vue'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useTheme } from '../composables/useTheme'
import brandMark from '../assets/fantasy-hub-mark.png'
import { pages } from '../router/pages'
import { useWorkbenchStore } from '../stores/workbench'
import { vSegment } from '../composables/segmentRail'
import GlobalSearch from './GlobalSearch.vue'
import WorkbenchAlerts from './WorkbenchAlerts.vue'

const { theme, toggleTheme } = useTheme()
const workbench = useWorkbenchStore()
const searchOpen = ref(false)
const alertsOpen = ref(false)
const scrolled = ref(false)
function syncScroll() { scrolled.value = window.scrollY > 8 }
const searchDialog = ref<InstanceType<typeof GlobalSearch>>()
const shortcut = navigator.userAgent.includes('Macintosh') ? '⌘K' : 'Ctrl K'
const syncText = computed(() => {
  const status = workbench.sync
  if (!status) return workbench.syncUnavailable ? '同步状态不可用' : '查询同步状态…'
  if (status.state === 'syncing') return '同步中 ' + status.percent + '%'
  if (status.state === 'error') return '同步异常'
  return '已同步 ' + status.percent + '%'
})
const syncIcon = computed(() => {
  if (workbench.syncUnavailable || workbench.sync?.state === 'error') return CircleAlert
  if (!workbench.sync || workbench.sync.state === 'syncing') return RefreshCw
  return CircleCheck
})

function showSearch() {
  alertsOpen.value = false
  if (searchOpen.value) searchDialog.value?.focus()
  else searchOpen.value = true
}

function showAlerts() {
  workbench.markAlertsRead()
  alertsOpen.value = true
}

function shortcutSearch(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    showSearch()
  }
}

onMounted(() => {
  window.addEventListener('keydown', shortcutSearch)
  window.addEventListener('scroll', syncScroll, { passive: true })
  syncScroll()
})
onUnmounted(() => {
  window.removeEventListener('keydown', shortcutSearch)
  window.removeEventListener('scroll', syncScroll)
})
</script>

<template>
  <header class="site-header" :data-scrolled="scrolled">
    <RouterLink to="/" class="brand" aria-label="Fantasy Hub 首页">
      <img :src="brandMark" alt="" class="brand-mark" width="50" height="50" />
      <span class="brand-text">
        <span class="brand-name">Fantasy Hub</span>
        <span class="brand-subtitle">个人知识工作台</span>
      </span>
    </RouterLink>

    <nav v-segment class="primary-nav" aria-label="主导航">
      <RouterLink v-for="page in pages" :key="page.name" :to="page.path" class="nav-link">
        <component :is="page.icon" :size="21" aria-hidden="true" />
        <span>{{ page.label }}</span>
        <span v-if="page.name === 'prs' && workbench.prCount" class="nav-badge" role="img" :aria-label="workbench.prCount + ' 条待处理 PR 反馈'">{{ Math.min(workbench.prCount, 99) }}</span>
        <span v-if="page.name === 'reviews' && workbench.dueCount" class="nav-dot" role="img" :aria-label="workbench.dueCount + ' 张待复习卡片'"></span>
      </RouterLink>
    </nav>

    <div class="header-tools">
      <div class="sync-details">
      <button type="button" class="sync-pill" aria-label="刷新同步状态" aria-describedby="sync-status-details" :data-state="workbench.syncUnavailable ? 'error' : workbench.sync?.state" :title="['刷新同步状态', syncText, workbench.sync?.last_synced_human].filter(Boolean).join(' · ')" @click="workbench.refreshSync">
        <component :is="syncIcon" :size="17" aria-hidden="true" />
        <span role="status">{{ syncText }}</span>
        <span v-if="workbench.sync?.last_synced_human" class="sync-time">· {{ workbench.sync.last_synced_human }}</span>
      </button>
      <div id="sync-status-details" class="sync-popover" role="tooltip">
        <strong>{{ syncText }}</strong>
        <span v-if="workbench.sync?.last_synced_human">上次同步 · {{ workbench.sync.last_synced_human }}</span>
        <span>{{ workbench.prCount }} 条待处理 PR · {{ workbench.dueCount }} 张待复习</span>
        <span>点击同步状态可刷新</span>
      </div>
      </div>

      <button type="button" class="global-search" aria-label="打开全局搜索" aria-haspopup="dialog" @click="showSearch">
        <Search :size="18" aria-hidden="true" />
        <span>搜索…</span>
        <kbd>{{ shortcut }}</kbd>
      </button>

      <button type="button" class="theme-toggle" aria-label="深色主题" :aria-pressed="theme === 'dark'" :title="theme === 'dark' ? '切换浅色主题' : '切换深色主题'" @click="toggleTheme">
        <Sun v-if="theme === 'light'" key="sun" :size="17" aria-hidden="true" />
        <Moon v-else key="moon" :size="17" aria-hidden="true" />
      </button>
      <button type="button" class="notifications" :aria-label="workbench.unread ? '工作台提醒，' + workbench.unread + ' 条未读' : '工作台提醒'" aria-haspopup="dialog" @click="showAlerts">
        <Bell :size="22" aria-hidden="true" />
        <span v-if="workbench.unread" class="bell-badge" aria-hidden="true">{{ Math.min(workbench.unread, 99) }}</span>
      </button>
      <div class="profile" title="林小帆">
        <span class="avatar" aria-hidden="true">L</span>
      </div>
    </div>
  </header>
  <GlobalSearch ref="searchDialog" v-model="searchOpen" />
  <WorkbenchAlerts v-model="alertsOpen" />
</template>

<style scoped>
.site-header {
  position: sticky;
  z-index: 10;
  top: 0;
  display: grid;
  grid-template-columns: minmax(max-content, 1fr) auto minmax(max-content, 1fr);
  align-items: center;
  gap: 0.6rem;
  min-height: var(--header-height);
  padding: 0.55rem var(--page-gutter);
  border-bottom: 1px solid var(--color-line);
  background: var(--color-paper);
}
.brand, .header-tools, .primary-nav, .nav-link, .sync-pill, .global-search {
  display: flex;
  align-items: center;
}
.brand { gap: 0.55rem; justify-self: start; }
.brand-mark { width: 2.15rem; height: auto; border-radius: var(--radius-control); }
.brand-text { display: grid; line-height: 1.2; }
.brand-name { font-weight: 720; white-space: nowrap; }
.brand-subtitle { color: var(--color-muted); font-size: 0.66rem; }
.primary-nav {
  gap: 0.1rem;
  padding: 0.18rem;
  background: var(--color-wash);
  border: 1px solid var(--color-line);
  border-radius: var(--radius-control);
}
.nav-link {
  position: relative;
  justify-content: center;
  gap: 0.3rem;
  min-height: 2rem;
  padding-inline: 0.53rem;
  border: 1px solid transparent;
  border-radius: 0.33rem;
  color: var(--color-muted);
  font-size: 0.81rem;
  white-space: nowrap;
}
.nav-link svg { width: 0.9rem; height: 0.9rem; }
.nav-link:hover, .router-link-active { color: var(--color-ink); background: var(--color-paper); }
.nav-link.router-link-active { border-color: var(--color-line-strong); font-weight: 650; }
.nav-badge, .nav-dot, .bell-badge {
  position: absolute;
  top: 0;
  right: 0;
  display: grid;
  min-width: 0.72rem;
  height: 0.72rem;
  padding-inline: 0.12rem;
  place-items: center;
  border-radius: var(--radius-pill);
  background: var(--color-accent);
  color: var(--color-paper);
  font-size: 0.51rem;
  line-height: 1;
}
.nav-dot { min-width: 0.32rem; height: 0.32rem; }
.header-tools { justify-self: end; gap: clamp(0.25rem, 0.8vw, 0.85rem); }
.sync-pill { gap: 0.27rem; color: var(--color-success); font-size: 0.73rem; white-space: nowrap; }
.sync-pill svg { width: 0.85rem; height: 0.85rem; }
.sync-pill[data-state="syncing"] { color: var(--color-warning); }
.sync-pill[data-state="error"] { color: var(--color-danger); }
.sync-time { display: none; }
.global-search {
  order: -1;
  gap: 0.35rem;
  min-height: 2rem;
  padding: 0.24rem 0.5rem;
  border: 1px solid var(--color-line);
  border-radius: var(--radius-control);
  background: var(--color-canvas);
  color: var(--color-muted);
  font-size: 0.77rem;
  white-space: nowrap;
}
kbd { font: inherit; padding-inline: 0.22rem; background: var(--color-wash); border-radius: 0.2rem; }
.notifications, .theme-toggle {
  position: relative;
  display: grid;
  width: 2rem;
  height: 2rem;
  place-items: center;
  border-radius: var(--radius-control);
}
.notifications:hover, .theme-toggle:hover { background: var(--color-wash); }
.avatar {
  display: grid;
  width: 1.75rem;
  height: 1.75rem;
  place-items: center;
  border-radius: 50%;
  background: var(--color-wash);
  font-size: 0.8rem;
  font-weight: 650;
}
@media (width < 72rem) {
  .global-search > span, .global-search > kbd { display: none; }
}
@media (width < 56rem) {
  .site-header { grid-template-columns: minmax(0, 1fr) auto; }
  .primary-nav { grid-row: 2; grid-column: 1 / -1; }
  .nav-link { flex: 1 0 auto; }
}
@media (width < 34rem) {
  .brand-subtitle, .profile, .sync-pill span, .nav-link svg { display: none; }
  .nav-link { padding-inline: 0.25rem; font-size: 0.75rem; }
  .brand-mark { width: 1.7rem; }
  .brand-name { font-size: 0.92rem; }
}
 .site-header[data-scrolled="true"] {
  background: color-mix(in srgb, var(--color-paper) 86%, transparent);
  backdrop-filter: blur(12px);
}
.site-header { transition: background-color 180ms ease; }
.sync-details { position: relative; }
.sync-popover {
  position: absolute; z-index: 2; inset: 100% 0 auto auto; width: max-content;
  max-width: min(15rem, 70vw); padding: .65rem .75rem; border: 1px solid var(--color-line);
  border-radius: var(--radius-control); background: var(--color-paper); color: var(--color-muted);
  display: none; gap: .25rem; font-size: .75rem;
}
.sync-popover strong { color: var(--color-ink); }
.sync-details:hover .sync-popover, .sync-details:focus-within .sync-popover { display: grid; }
.sync-pill[data-state="syncing"] svg { animation: workbench-pulse 1.3s ease-in-out infinite alternate; }
.theme-toggle svg { animation: theme-icon-in 220ms ease-out both; }
@keyframes theme-icon-in { from { transform: rotate(-110deg) scale(.65); } }
.primary-nav { --segment-fill: var(--color-paper); --segment-border: var(--color-line-strong); }
</style>
