<script setup lang="ts">
import { Bell, CircleAlert, CircleCheck, RefreshCw, Search } from '@lucide/vue'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import brandMark from '../assets/fantasy-hub-mark.png'
import { pages } from '../router/pages'
import { useWorkbenchStore } from '../stores/workbench'
import GlobalSearch from './GlobalSearch.vue'
import WorkbenchAlerts from './WorkbenchAlerts.vue'

const workbench = useWorkbenchStore()
const searchOpen = ref(false)
const alertsOpen = ref(false)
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

onMounted(() => window.addEventListener('keydown', shortcutSearch))
onUnmounted(() => window.removeEventListener('keydown', shortcutSearch))
</script>

<template>
  <header class="site-header">
    <RouterLink to="/" class="brand" aria-label="Fantasy Hub 首页">
      <img :src="brandMark" alt="" class="brand-mark" width="50" height="50" />
      <span class="brand-text">
        <span class="brand-name">Fantasy Hub</span>
        <span class="brand-subtitle">个人知识工作台</span>
      </span>
    </RouterLink>

    <nav class="primary-nav" aria-label="主导航">
      <RouterLink v-for="page in pages" :key="page.name" :to="page.path" class="nav-link">
        <component :is="page.icon" :size="21" aria-hidden="true" />
        <span>{{ page.label }}</span>
        <span v-if="page.name === 'prs' && workbench.prCount" class="nav-badge" role="img" :aria-label="workbench.prCount + ' 条待处理 PR 反馈'">{{ Math.min(workbench.prCount, 99) }}</span>
        <span v-if="page.name === 'reviews' && workbench.dueCount" class="nav-dot" role="img" :aria-label="workbench.dueCount + ' 张待复习卡片'"></span>
      </RouterLink>
    </nav>

    <div class="header-tools">
      <button type="button" class="sync-pill" :data-state="workbench.syncUnavailable ? 'error' : workbench.sync?.state" title="刷新同步状态" @click="workbench.refreshSync">
        <component :is="syncIcon" :size="17" aria-hidden="true" />
        <span role="status">{{ syncText }}</span>
        <span v-if="workbench.sync?.last_synced_human" class="sync-time">· {{ workbench.sync.last_synced_human }}</span>
      </button>

      <button type="button" class="global-search" aria-label="打开全局搜索" aria-haspopup="dialog" @click="showSearch">
        <Search :size="18" aria-hidden="true" />
        <span>搜索收藏、文档或 PR</span>
        <kbd>{{ shortcut }}</kbd>
      </button>

      <button type="button" class="notifications" :aria-label="workbench.unread ? '工作台提醒，' + workbench.unread + ' 条未读' : '工作台提醒'" aria-haspopup="dialog" @click="showAlerts">
        <Bell :size="22" aria-hidden="true" />
        <span v-if="workbench.unread" class="bell-badge" aria-hidden="true">{{ Math.min(workbench.unread, 99) }}</span>
      </button>
      <div class="profile">
        <span class="avatar" aria-hidden="true">L</span>
        <span class="profile-name">林小帆</span>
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
  display: flex;
  align-items: center;
  gap: var(--header-gap);
  min-height: 4rem;
  padding: 0.5rem var(--page-gutter);
  border-bottom: 1px solid var(--color-line);
  background: var(--color-paper);
}

.brand,
.header-tools,
.primary-nav,
.nav-link,
.profile,
.sync-pill {
  display: flex;
  align-items: center;
}

.brand {
  flex: none;
  gap: 0.65rem;
}

.brand-mark {
  width: clamp(2.4rem, 2.8vw, 3.125rem);
  height: auto;
  border-radius: var(--radius-control);
}

.brand-text {
  display: grid;
  gap: 0.16rem;
}

.brand-name {
  font-family: var(--font-editorial);
  font-size: clamp(1.35rem, 1.85vw, 2rem);
  font-weight: 700;
  line-height: 1;
  white-space: nowrap;
}

.brand-subtitle {
  color: var(--color-muted);
  font-size: 0.65rem;
  letter-spacing: 0.15em;
}

.primary-nav {
  flex: 1 1 auto;
  justify-content: flex-end;
  gap: clamp(0.2rem, 0.6vw, 0.75rem);
}

.nav-link {
  position: relative;
  gap: 0.4rem;
  min-height: 2.25rem;
  padding: 0.38rem clamp(0.4rem, 0.75vw, 0.95rem);
  border: 1px solid transparent;
  border-radius: var(--radius-control);
  font-size: clamp(0.875rem, 1vw, 1.0625rem);
  white-space: nowrap;
}

.nav-link:hover {
  background: var(--color-wash);
}

.nav-link.router-link-exact-active {
  border-color: var(--color-brown);
  background: var(--color-brown);
  color: var(--color-paper);
}

.nav-link.router-link-exact-active::after {
  position: absolute;
  right: 35%;
  bottom: -0.37rem;
  left: 35%;
  height: 2px;
  border-radius: var(--radius-pill);
  background: var(--color-accent);
  content: "";
}

.nav-badge, .nav-dot, .bell-badge {
  position: absolute;
  z-index: 1;
  display: grid;
  place-items: center;
  border-radius: var(--radius-pill);
  background: #bd6926;
  color: white;
}

.nav-badge {
  top: -0.28rem;
  right: 0;
  min-width: 0.85rem;
  height: 0.85rem;
  padding: 0 0.16rem;
  font-size: 0.57rem;
  line-height: 1;
}

.nav-dot { top: 0.09rem; right: 0.05rem; width: 0.38rem; height: 0.38rem; }

.header-tools {
  flex: none;
  gap: var(--header-gap);
}

.sync-pill {
  gap: 0.35rem;
  min-height: 2rem;
  padding: 0.25rem 0.55rem;
  border: 1px solid var(--color-success-line);
  border-radius: var(--radius-control);
  background: var(--color-success-surface);
  color: var(--color-success);
  font-size: 0.8125rem;
  font-weight: 600;
  white-space: nowrap;
}

.sync-time {
  color: var(--color-muted);
  font-weight: 400;
}

.sync-pill[data-state="syncing"] {
  color: #794e1d;
  border-color: var(--color-line-strong);
  background: var(--color-wash);
}

.sync-pill[data-state="error"] {
  color: var(--color-danger);
  border-color: #deb1a6;
  background: #f9e9e3;
}

.global-search {
  display: flex;
  align-items: center;
  gap: 0.33rem;
  width: clamp(10rem, 16vw, 17rem);
  min-height: 2.15rem;
  padding: 0.22rem 0.44rem;
  border: 1px solid var(--color-line-strong);
  border-radius: var(--radius-control);
  background: var(--color-canvas);
  color: var(--color-muted);
}

.global-search > svg { flex: none; }
.global-search > span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: left; font-size: 0.79rem; }

kbd {
  border-radius: 0.25rem;
  padding: 0.08rem 0.28rem;
  background: var(--color-wash);
  color: var(--color-ink);
  font-family: inherit;
  font-size: 0.75rem;
  white-space: nowrap;
}

.notifications {
  position: relative;
  display: inline-flex;
  padding: 0.19rem;
}

.bell-badge { top: -0.24rem; right: -0.27rem; min-width: 0.87rem; height: 0.87rem; padding: 0 0.15rem; font-size: 0.59rem; }

.profile {
  gap: 0.55rem;
  padding-left: var(--header-gap);
  border-left: 1px solid var(--color-line);
  white-space: nowrap;
  font-size: 0.875rem;
}

.avatar {
  display: grid;
  width: 2.25rem;
  height: 2.25rem;
  place-items: center;
  border-radius: 50%;
  background: var(--color-accent);
  color: white;
  font-weight: 600;
}

@media (width < 76rem) {
  .global-search {
    width: 2.15rem;
    justify-content: center;
    padding: 0;
  }
  .global-search > span, .global-search > kbd { display: none; }
}

@media (width < 68rem) {
  .profile-name {
    display: none;
  }
}

@media (width < 64rem) {
  .site-header {
    flex-wrap: wrap;
    justify-content: space-between;
  }

  .primary-nav {
    flex-basis: 100%;
    order: 1;
    justify-content: space-between;
    overflow-x: auto;
    padding: 0.25rem 0.25rem 0.45rem;
    scrollbar-width: thin;
  }
}

@media (width < 34rem) {
  .nav-link svg,
  .profile,
  .sync-time {
    display: none;
  }
}

@media (width < 25rem) {
  .brand-mark {
    width: 2rem;
  }

  .brand-name {
    font-size: 1.04rem;
  }
  .brand-subtitle { display: none; }
  .header-tools { gap: 0.43rem; }
}
</style>
