<script setup lang="ts">
import { ArrowRight, BookOpen, Bookmark, GitPullRequest, Search } from '@lucide/vue'
import { ElDialog, ElInput } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/input/style/css'
import { computed, nextTick, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { request } from '../api'
import type { GlobalSearch } from '../types/system'

const open = defineModel<boolean>({ required: true })
const router = useRouter()
const input = ref<InstanceType<typeof ElInput>>()
const query = ref('')
const term = computed(() => query.value.trim())
const result = shallowRef<GlobalSearch>()
const loading = ref(false)
const error = ref('')
const activeKey = ref('')
const rows = new Map<string, HTMLButtonElement>()
let current: AbortController | undefined
let debounce: ReturnType<typeof setTimeout> | undefined

const groups = computed(() => {
  const value = result.value
  if (!value) return []
  return [
    {
      title: '收藏', icon: Bookmark, page: 'bookmarks',
      rows: value.bookmarks.map((item) => ({ ...item, detail: item.url })),
    },
    {
      title: '知识库', icon: BookOpen, page: 'knowledge',
      rows: value.documents.map((item) => ({ ...item, detail: { markdown: 'Markdown', pdf: 'PDF', rss: 'RSS' }[item.source_type] })),
    },
    {
      title: 'PR 监控', icon: GitPullRequest, page: 'prs',
      rows: value.prs.map((item) => ({ ...item, detail: item.repo_full_name })),
    },
  ].filter((group) => group.rows.length)
})

const matches = computed(() => groups.value.flatMap((group) => group.rows.map((row) => ({
  key: group.page + row.id, page: group.page, id: row.id, title: row.title,
}))))

function cancelSearch() {
  clearTimeout(debounce)
  current?.abort()
}

async function search() {
  cancelSearch()
  const controller = new AbortController()
  current = controller
  loading.value = true
  error.value = ''
  try {
    const value = await request('search', { q: term.value }, { signal: controller.signal })
    if (!controller.signal.aborted) {
      result.value = value
      activeKey.value = matches.value[0]?.key ?? ''
    }
  } catch (problem) {
    if (!controller.signal.aborted) error.value = problem instanceof Error ? problem.message : '搜索失败'
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

watch([open, term], ([visible, value]) => {
  cancelSearch()
  result.value = undefined
  error.value = ''
  activeKey.value = ''
  loading.value = Boolean(visible && value)
  if (loading.value) debounce = setTimeout(() => { void search() }, 150)
  if (!visible) query.value = ''
}, { flush: 'sync' })

function focus() {
  input.value?.focus()
}

function go(page: string, id: string, title: string) {
  open.value = false
  void router.push({ name: page, query: { focus: id, q: title } })
}

function setRow(key: string, node: unknown) {
  if (node instanceof HTMLButtonElement) rows.set(key, node)
  else rows.delete(key)
}

async function keydown(event: Event) {
  if (!(event instanceof KeyboardEvent) || event.isComposing || !matches.value.length) return
  const index = matches.value.findIndex((item) => item.key === activeKey.value)
  if (event.key === 'Enter') {
    event.preventDefault()
    const match = matches.value[index] ?? matches.value[0]
    go(match.page, match.id, match.title)
  } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    const offset = event.key === 'ArrowDown' ? 1 : -1
    const target = matches.value[(index + offset + matches.value.length) % matches.value.length]
    activeKey.value = target.key
    await nextTick()
    rows.get(target.key)?.scrollIntoView({ block: 'nearest' })
  }
}

onUnmounted(cancelSearch)
defineExpose({ focus })
</script>

<template>
  <ElDialog v-model="open" title="全局搜索" width="min(36rem, calc(100vw - 2rem))" append-to-body @opened="focus">
    <section class="workbench-search" aria-label="跨页搜索">
      <ElInput
        ref="input"
        v-model="query"
        clearable
        placeholder="搜索收藏、文档或 PR…"
        aria-label="输入全局搜索关键词"
        @keydown="keydown"
      >
        <template #prefix><Search :size="17" aria-hidden="true" /></template>
      </ElInput>
      <p v-if="loading" class="workbench-search-state" role="status">正在搜索…</p>
      <p v-else-if="error" class="workbench-search-state workbench-error" role="alert">
        {{ error }} <button type="button" class="workbench-text-button" @click="search">重试</button>
      </p>
      <p v-else-if="term && !matches.length" class="workbench-search-state" role="status">没有找到匹配的收藏、文档或 PR。</p>
      <div v-else-if="matches.length" class="workbench-results">
        <section v-for="group in groups" :key="group.page" :aria-label="group.title + '搜索结果'">
          <h3><component :is="group.icon" :size="15" aria-hidden="true" />{{ group.title }} <small>{{ group.rows.length }}</small></h3>
          <ul>
            <li v-for="item in group.rows" :key="item.id">
              <button
                :ref="(node) => setRow(group.page + item.id, node)"
                class="workbench-result"
                type="button"
                :data-active="activeKey === group.page + item.id"
                @click="go(group.page, item.id, item.title)"
              >
                <span><strong>{{ item.title }}</strong><small>{{ item.detail }}</small></span>
                <ArrowRight :size="15" aria-hidden="true" />
              </button>
            </li>
          </ul>
        </section>
      </div>
    </section>
  </ElDialog>
</template>
