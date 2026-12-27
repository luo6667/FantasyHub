<script setup lang="ts">
import { LibraryBig, Search } from '@lucide/vue'
import { ElInput } from 'element-plus'
import 'element-plus/es/components/input/style/css'
import { computed } from 'vue'
import DocumentMark from '../../components/DocumentMark.vue'
import type { ReviewFilter, ReviewSource } from '../../types/reviews'
import { filterLabels, reviewFilters, sourceStatus, sourceSummary } from './presentation'

const props = defineProps<{ visible: ReviewSource[]; total: number; selected: string; filter: ReviewFilter; busy: boolean }>()
const query = defineModel<string>('query', { required: true })
defineEmits<{ select: [id: string]; filter: [value: ReviewFilter] }>()
const hasQuery = computed(() => Boolean(query.value.trim()))
</script>

<template>
  <aside class="rv-sources" aria-labelledby="rv-sources-title">
    <div class="rv-sources-header">
      <h2 id="rv-sources-title">复习来源</h2>
      <span class="rv-pill">{{ total }} 张</span>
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

    <button type="button" class="rv-source-all" :aria-pressed="!selected" :disabled="busy" @click="$emit('select', '')">
      <LibraryBig :size="17" aria-hidden="true" /> 全部来源 <span>{{ total }} 张</span>
    </button>

    <ul v-if="visible.length" class="rv-source-list">
      <li v-for="item in visible" :key="item.doc_id">
        <button type="button" :aria-pressed="selected === item.doc_id" :disabled="busy" class="rv-source-row" @click="$emit('select', item.doc_id)">
          <DocumentMark :kind="item.source_type" />
          <span class="rv-source-body">
            <strong :title="item.title">{{ item.title }}</strong>
            <small>{{ sourceSummary(item) }}</small>
            <small class="rv-source-status" :data-status="item.status">{{ sourceStatus(item) }}</small>
          </span>
          <span class="rv-source-count">{{ props.filter === 'due' ? item.due_count : item.card_count }} 张</span>
        </button>
      </li>
    </ul>
    <p v-else class="rv-muted rv-sources-empty">{{ hasQuery ? '没有匹配的来源。' : '导入知识库文档后，可在这里复习自动抽取的卡片。' }}</p>
  </aside>
</template>
