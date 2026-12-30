<script setup lang="ts">
import ListPager from '../../components/ListPager.vue'
import { useServerPage } from '../../composables/useServerPage'
import { FileText, Pencil } from '@lucide/vue'
import { ElDialog, ElInput } from 'element-plus'
import { computed, ref } from 'vue'
import { request } from '../../api'
import { apiUrl } from '../../api/config'
import type { ReviewCard, ReviewSource } from '../../types/reviews'
import { errorText } from './presentation'

const props = defineProps<{ source: ReviewSource; revision: number }>()
const emit = defineEmits<{ close: []; edit: [card: ReviewCard]; excerpt: [card: ReviewCard] }>()
const query = ref('')
const { rows: visible, page, pages: pageCount, total, loading, error } = useServerPage(
  (params, signal) => request('reviewPointPage', { ...params, id: props.source.doc_id }, { signal }),
  { query: () => query.value, filters: () => props.source.doc_id, revision: () => props.revision },
)
const groups = computed(() => {
  const sections = new Map<string, ReviewCard[]>()
  for (const card of visible.value) {
    const heading = card.heading_path || '正文'
    const section = sections.get(heading) ?? []
    section.push(card)
    sections.set(heading, section)
  }
  return sections
})
</script>

<template>
  <ElDialog
    :model-value="true"
    :title="source.title"
    width="min(44rem, calc(100vw - 2rem))"
    append-to-body
    @update:model-value="(value) => { if (!value) emit('close') }"
  >
    <div class="rv-points">
      <div class="rv-point-actions">
        <strong>{{ total }} 个知识点</strong>
        <a class="rv-link" :href="apiUrl('/reviews/sources/' + source.doc_id + '/original')" target="_blank" rel="noopener">
          <FileText :size="15" aria-hidden="true" /> 打开原文件
        </a>
      </div>
      <ElInput v-model="query" aria-label="搜索知识点" placeholder="搜索卡片问题…" clearable />
      <p v-if="error" class="rv-error" role="alert">{{ errorText(error, '加载知识点失败') }}</p>
      <p v-else-if="loading && !visible.length" class="rv-muted" role="status">正在读取知识点…</p>
      <p v-else-if="!visible.length" class="rv-muted">还没有知识点。</p>
      <ListPager v-model="page" :pages="pageCount" label="知识点分页" />
      <section v-for="[heading, section] in groups" :key="heading" class="rv-point-section">
        <h3>{{ heading }}</h3>
        <article v-for="card in section" :key="card.id" class="rv-point">
          <details>
            <summary>{{ card.question }}</summary>
            <p>{{ card.answer }}</p>
          </details>
          <div class="rv-point-actions">
            <button v-if="card.chunk_id" type="button" class="rv-link" @click="emit('excerpt', card)">原文定位</button>
            <button type="button" class="rv-link" @click="emit('edit', card)"><Pencil :size="14" aria-hidden="true" /> 编辑卡片</button>
          </div>
        </article>
      </section>
    </div>
  </ElDialog>
</template>
