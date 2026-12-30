<script setup lang="ts">
import { ChevronDown, LibraryBig, Search } from '@lucide/vue'
import { ElPopover } from 'element-plus'
import 'element-plus/es/components/popover/style/css'
import { nextTick, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { request } from '../../api'
import type { ReviewCategory, ReviewFilter, ReviewSource } from '../../types/reviews'
import { sourceCardCount } from './presentation'

const selected = defineModel<string>({ required: true })
const props = defineProps<{ source?: ReviewSource; total: number; filter: ReviewFilter; categories: ReviewCategory[]; revision: number; disabled: boolean }>()
const open = ref(false)
const query = ref('')
const term = ref('')
const search = ref<HTMLInputElement>()
const viewport = ref<HTMLElement>()
const trigger = ref<HTMLButtonElement>()
const options = shallowRef<ReviewSource[]>([])
const page = ref(0)
const more = ref(false)
const loading = ref(false)
const failure = ref(false)
const countsFor = (source: ReviewSource) => sourceCardCount(source, props.filter)
let controller: AbortController | undefined

async function load(next: number) {
  controller?.abort()
  const active = new AbortController()
  controller = active
  loading.value = true
  failure.value = false
  try {
    const result = await request('reviewSourcePage', {
      page: next, page_size: 16, q: term.value || undefined, filter: props.filter, categories: props.categories,
    }, { signal: active.signal })
    if (active.signal.aborted) return
    options.value = next === 1 ? result.items : [...options.value, ...result.items.filter((row) => !options.value.some((item) => item.doc_id === row.doc_id))]
    page.value = result.page
    more.value = result.page * result.page_size < result.total
  } catch {
    if (!active.signal.aborted) failure.value = true
  } finally {
    if (!active.signal.aborted) loading.value = false
  }
}

function clearOptions() {
  controller?.abort()
  page.value = 0
  options.value = []
  more.value = false
  loading.value = false
  failure.value = false
  viewport.value?.scrollTo({ top: 0 })
}

watch(() => query.value.trim(), (next, _old, onCleanup) => {
  clearOptions()
  const apply = () => {
    if (next === term.value) {
      if (open.value) void load(1)
    } else {
      term.value = next
    }
  }
  if (!next) { apply(); return }
  loading.value = true
  const timer = setTimeout(apply, 500)
  onCleanup(() => clearTimeout(timer))
})

watch([open, term, () => props.filter, () => props.categories, () => props.revision], ([visible, text]) => {
  clearOptions()
  if (visible && text === query.value.trim()) void load(1)
  else if (visible) loading.value = true
})

onScopeDispose(() => controller?.abort())

function loadMore() {
  if (more.value && !loading.value) void load(page.value + 1)
}

function onScroll() {
  const list = viewport.value
  if (list && list.scrollTop + list.clientHeight >= list.scrollHeight - 48) loadMore()
}

function close() {
  open.value = false
  query.value = ''
  void nextTick(() => trigger.value?.focus())
}

function choose(id: string) {
  selected.value = id
  close()
}
</script>

<template>
  <ElPopover v-model:visible="open" placement="bottom-end" trigger="click" :width="282"
    @after-enter="search?.focus()" @hide="query = ''">
    <template #reference>
      <button ref="trigger" type="button" class="rv-source-select" aria-label="选择复习来源" :aria-expanded="open"
        aria-haspopup="dialog" :disabled="disabled" :title="source?.title">
        <LibraryBig :size="17" aria-hidden="true" />
        <span>{{ source?.title ?? (selected ? '正在加载来源…' : '全部来源 · ' + total + ' 张') }}</span>
        <ChevronDown :size="15" aria-hidden="true" />
      </button>
    </template>
    <div class="rv-source-menu" role="dialog" aria-label="选择复习来源" @keydown.esc.stop.prevent="close">
      <label class="rv-source-search">
        <Search :size="16" aria-hidden="true" />
        <input ref="search" v-model="query" type="search" aria-label="搜索来源" placeholder="搜索复习来源…">
      </label>
      <button type="button" :aria-pressed="!selected" @click="choose('')">全部来源 <small>{{ total }} 张</small></button>
      <div ref="viewport" class="rv-source-options" @scroll.passive="onScroll">
        <button v-for="item in options" :key="item.doc_id" type="button" :aria-pressed="selected === item.doc_id"
          :title="item.title" @click="choose(item.doc_id)"><span>{{ item.title }}</span><small>{{ countsFor(item) }} 张</small></button>
        <p v-if="loading" role="status">正在加载…</p>
        <button v-else-if="failure" type="button" @click="load(page + 1)">加载失败，重试</button>
        <p v-else-if="!options.length">没有匹配的来源</p>
        <button v-else-if="more" type="button" @click="loadMore">加载更多</button>
      </div>
    </div>
  </ElPopover>
</template>
