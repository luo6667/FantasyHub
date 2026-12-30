<script setup lang="ts">
import ListPager from '../../components/ListPager.vue'
import { useServerPage } from '../../composables/useServerPage'
import { Search } from '@lucide/vue'
import { ElDialog, ElInput } from 'element-plus'
import 'element-plus/es/components/input/style/css'
import { computed, ref, watch } from 'vue'
import { request } from '../../api'
import type { ReviewSource } from '../../types/reviews'
import { errorText } from './presentation'

const props = defineProps<{ sources: ReviewSource[] }>()
const emit = defineEmits<{ close: [] }>()
const tableViewport = ref<HTMLElement>()
const order = ref<'desc' | 'asc'>('desc')
const query = ref('')
const dateFormat = new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' })
const sourceTitles = computed(() => new Map(props.sources.map((source) => [source.doc_id, source.title])))
const { rows: visible, page, pages: pageCount, loading, error, reload } = useServerPage(
  (params, signal) => request('reviewCardPage', { ...params, order: order.value === 'desc' ? 'count_desc' : 'count_asc' }, { signal }),
  { size: 40, query: () => query.value, filters: () => order.value },
)
watch([visible, page], () => { tableViewport.value?.scrollTo({ top: 0 }) })

function reviewedDate(value: string | null) {
  if (!value) return '未复习'
  const date = new Date(value)
  return Number.isFinite(date.valueOf()) ? dateFormat.format(date) : '未复习'
}

</script>

<template>
  <ElDialog
    :model-value="true"
    title="复习汇总"
    width="min(48rem, calc(100vw - 2rem))"
    append-to-body
    @update:model-value="(open) => { if (!open) emit('close') }"
  >
    <div class="rv-summary">
      <div class="rv-summary-controls">
        <ElInput v-model="query" aria-label="搜索卡片问题" placeholder="搜索卡片问题…" clearable>
          <template #prefix><Search :size="16" aria-hidden="true" /></template>
        </ElInput>
        <select v-model="order" class="rv-summary-order" aria-label="按复习次数排序">
          <option value="desc">复习次数从多到少</option>
          <option value="asc">复习次数从少到多</option>
        </select>
      </div>
      <div v-if="error" class="rv-notice rv-error" role="alert">
        <span>{{ errorText(error, '加载复习汇总失败') }}</span>
        <button type="button" class="rv-button" @click="reload">重试</button>
      </div>
      <p v-else-if="loading" class="rv-muted" role="status">正在加载复习汇总…</p>
      <p v-else-if="!visible.length" class="rv-muted">{{ query.trim() ? '没有匹配的卡片。' : '暂无复习卡片。' }}</p>
      <div v-else ref="tableViewport" class="rv-summary-table">
        <table aria-label="每张卡片的复习汇总">
          <thead>
            <tr>
              <th scope="col">卡片问题</th>
              <th scope="col" :aria-sort="order === 'desc' ? 'descending' : 'ascending'">复习次数</th>
              <th scope="col">最后一次复习</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="card in visible" :key="card.id">
              <td>
                <strong>{{ card.question }}</strong>
                <small v-if="sourceTitles.has(card.doc_id)">{{ sourceTitles.get(card.doc_id) }}</small>
              </td>
              <td>{{ card.review_count }} 次</td>
              <td>{{ reviewedDate(card.last_reviewed_at) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <ListPager v-model="page" :pages="pageCount" label="复习汇总分页" />
    </div>
  </ElDialog>
</template>

<style scoped>
.rv-summary { display: grid; gap: 0.8rem; }
.rv-summary-controls { display: flex; align-items: center; flex-wrap: wrap; gap: 0.5rem; }
.rv-summary-controls .el-input { flex: 1 1 12rem; }
.rv-summary-order {
  padding: 0.4rem;
  margin-inline-start: auto;
  border: 1px solid var(--color-line);
  border-radius: var(--radius-control);
  background: var(--color-wash);
  color: var(--color-ink);
}
.rv-summary-table { max-height: 58dvh; overflow: auto; }
.rv-summary-table table { width: 100%; text-align: left; }
.rv-summary-table :is(td, th) { padding: 0.5rem 0.45rem; vertical-align: top; border-bottom: 1px solid var(--color-line); }
.rv-summary-table th { position: sticky; top: 0; background: var(--color-paper); color: var(--color-ink); }
.rv-summary-table :is(td, th):not(:first-child) { width: 1%; white-space: nowrap; font-variant-numeric: tabular-nums; }
.rv-summary-table strong { color: var(--color-ink); font-weight: 600; overflow-wrap: anywhere; }
.rv-summary-table small { display: block; color: var(--color-muted); overflow-wrap: anywhere; }
</style>
