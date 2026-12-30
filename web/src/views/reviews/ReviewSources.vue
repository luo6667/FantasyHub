<script setup lang="ts">
import ListPager from '../../components/ListPager.vue'
import { useServerPage } from '../../composables/useServerPage'
import { LibraryBig, Search, Tag, Trash2, Upload } from '@lucide/vue'
import { ElInput } from 'element-plus'
import 'element-plus/es/components/input/style/css'
import { computed } from 'vue'
import { request } from '../../api'
import ReviewCategoryPicker from './ReviewCategoryPicker.vue'
import DocumentMark from '../../components/DocumentMark.vue'
import type { ReviewCategory, ReviewFilter, ReviewSource } from '../../types/reviews'
import { filterLabels, reviewCategories, reviewFilters, sourceCardCount, sourceStatus, sourceSummary } from './presentation'

const props = defineProps<{ focusedId: string; revision: number; total: number; selected: string; filter: ReviewFilter; busy: boolean }>()
const query = defineModel<string>('query', { required: true })
const categories = defineModel<ReviewCategory[]>('categories', { required: true })
defineEmits<{ categoriesEdit: [source: ReviewSource]; select: [id: string]; filter: [value: ReviewFilter]; import: []; points: [source: ReviewSource]; retry: [id: string]; delete: [source: ReviewSource] }>()
const { rows: pageItems, page, pages: pageCount, loading, error, reload } = useServerPage(
  (params, signal) => request('reviewSourcePage', { ...params, filter: props.filter, categories: categories.value }, { signal }),
  { size: 24, query: () => query.value, filters: () => [props.filter, categories.value], focus: () => props.focusedId, revision: () => props.revision },
)
const hasQuery = computed(() => Boolean(query.value.trim()))
</script>

<template>
  <aside class="rv-sources" aria-labelledby="rv-sources-title">
    <div class="rv-sources-header">
      <h2 id="rv-sources-title">复习资料</h2>
      <button type="button" class="rv-button" @click="$emit('import')"><Upload :size="15" aria-hidden="true" /> 导入资料</button>
    </div>
    <ElInput v-model="query" placeholder="搜索复习卡片…" aria-label="搜索复习卡片或来源" clearable class="rv-search">
      <template #prefix><Search :size="17" aria-hidden="true" /></template>
    </ElInput>
    <div class="rv-filters" role="group" aria-label="复习状态筛选">
      <button
        v-for="value in reviewFilters"
        :key="value"
        type="button"
        :aria-pressed="value === props.filter"
        :data-review-filter="value"
        :disabled="busy"
        @click="$emit('filter', value)"
      >{{ filterLabels[value] }}</button>
    </div>

    <ReviewCategoryPicker v-model="categories" class="rv-source-category-filter" label="按资料标签筛选" :disabled="busy" />

    <button type="button" class="rv-source-all" :aria-pressed="!selected" :disabled="busy" @click="$emit('select', '')">
      <LibraryBig :size="17" aria-hidden="true" /> 全部来源 <span>{{ total }} 张</span>
    </button>

    <ListPager v-model="page" :pages="pageCount" label="复习资料分页" />
    <ul v-if="pageItems.length" class="rv-source-list">
      <li
        v-for="item in pageItems"
        :key="item.doc_id"
        class="rv-source-item"
        :data-selected="selected === item.doc_id"
        :data-busy="busy || undefined"
        @click="!busy && $emit('select', item.doc_id)"
      >
        <div class="rv-source-heading">
          <button type="button" :aria-pressed="selected === item.doc_id" :disabled="busy" class="rv-source-row">
            <DocumentMark :kind="item.source_type" />
            <span class="rv-source-body">
              <strong :title="item.title">{{ item.title }}</strong>
              <small>{{ sourceSummary(item) }}</small>
            </span>
            <span class="rv-source-count">{{ sourceCardCount(item, props.filter) }} 张</span>
          </button>
          <button type="button" class="rv-source-delete rv-source-tag-edit"
            :aria-label="'编辑《' + item.title + '》的资料标签'" title="编辑资料标签" :disabled="busy"
            @click.stop="$emit('categoriesEdit', item)">
            <Tag :size="15" aria-hidden="true" />
          </button>
          <button type="button" class="rv-source-delete" :aria-label="'删除资料《' + item.title + '》'"
            title="删除资料" :disabled="busy" @click.stop="$emit('delete', item)">
            <Trash2 :size="15" aria-hidden="true" />
          </button>
        </div>
        <div class="rv-source-actions">
          <small class="rv-source-status" :data-status="item.status">{{ sourceStatus(item) }}</small>
          <div v-if="item.categories?.length" class="rv-source-categories">
            <span v-for="category in reviewCategories.filter(({ id }) => item.categories.includes(id))" :key="category.id" class="rv-pill">
              {{ category.label }}
            </span>
          </div>
          <button v-if="item.status === 'ready'" type="button" class="rv-link" @click.stop="$emit('points', item)">查看知识点</button>
          <button v-else-if="item.status === 'failed'" type="button" class="rv-link" @click="$emit('retry', item.doc_id)">重新生成</button>
        </div>
        <p v-if="item.error_msg" class="rv-source-error rv-error">{{ item.error_msg }}</p>
      </li>
    </ul>
    <p v-else-if="error" class="rv-error" role="alert">资料加载失败。<button type="button" class="rv-link" @click="reload">重试</button></p>
    <p v-else-if="loading" class="rv-muted" role="status">正在加载资料…</p>
    <p v-else class="rv-muted rv-sources-empty">{{ hasQuery || categories.length || props.filter !== 'all' ? '没有匹配的资料。' : '导入 PDF 或 Markdown 后，可在这里查看并复习知识点。' }}</p>
  </aside>
</template>
