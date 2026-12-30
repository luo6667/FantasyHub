<script setup lang="ts">
import { ElDialog } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { request } from '../api'
import type { ReviewExcerpt } from '../types/reviews'
const props = defineProps<{ source: { chunk_id: string; doc_title: string; heading_path: string }; original?: string }>()
const emit = defineEmits<{ close: [] }>()
const chunk = shallowRef<ReviewExcerpt>()
const loading = ref(false)
const error = ref('')
let current: AbortController | undefined
const location = computed(() => {
  const detail = chunk.value
  return [detail?.page_no != null ? '第 ' + detail.page_no + ' 页' : '', detail?.heading_path || props.source.heading_path].filter(Boolean).join(' · ')
})

async function load() {
  current?.abort()
  const controller = new AbortController()
  current = controller
  loading.value = true
  error.value = ''
  try {
    chunk.value = await request('reviewExcerpt', props.source.chunk_id, { signal: controller.signal })
  } catch (problem) {
    if (!controller.signal.aborted) error.value = problem instanceof Error ? problem.message : '原文定位失败'
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

onMounted(load)
onUnmounted(() => current?.abort())
</script>

<template>
  <ElDialog
    :model-value="true"
    title="引用原文"
    width="min(40rem, calc(100vw - 2rem))"
    append-to-body
    @update:model-value="(value) => { if (!value) emit('close') }"
  >
    <div class="rv-excerpt">
      <h3>{{ source.doc_title }}</h3>
      <p class="excerpt-muted">{{ location }}</p>
      <p v-if="loading" class="excerpt-muted" role="status">正在定位原文…</p>
      <div v-else-if="error" role="alert" class="excerpt-error">
        {{ error }} <button type="button" @click="load">重试</button>
      </div>
      <blockquote v-if="chunk?.content">{{ chunk.content }}</blockquote>
      <a v-if="original" class="rv-link" :href="chunk?.page_no ? original + '#page=' + chunk.page_no : original" target="_blank" rel="noopener">打开原文件</a>
    </div>
  </ElDialog>
</template>

<style scoped>
.rv-excerpt { display: grid; gap: 0.56rem; }
.rv-excerpt h3 { color: var(--color-ink); font-size: 1rem; font-weight: 700; }
.rv-excerpt blockquote { padding: 0.6rem 0.68rem; border-left: 3px solid var(--color-accent); background: var(--color-wash); color: var(--color-ink); line-height: 1.66; white-space: pre-wrap; overflow-wrap: anywhere; }
.excerpt-muted { color: var(--color-muted); font-size: 0.81rem; }
.excerpt-error { color: var(--color-danger); font-size: 0.81rem; }
.excerpt-error button { margin-left: 0.4rem; color: var(--color-accent-text); font-weight: 600; }
.excerpt-error button:hover { color: var(--color-accent-hover); }
</style>
