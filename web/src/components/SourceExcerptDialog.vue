<script setup lang="ts">
import { ElDialog } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { request } from '../api'
import type { Citation, KnowledgeChunk } from '../types/knowledge'

type ExcerptSource = Pick<Citation, 'chunk_id' | 'doc_title' | 'heading_path'> & Partial<Pick<Citation, 'page_no' | 'snippet'>>
const props = defineProps<{ source: ExcerptSource; snapshot?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const chunk = shallowRef<KnowledgeChunk>()
const loading = ref(false)
const error = ref('')
let current: AbortController | undefined
const location = computed(() => {
  const detail = chunk.value ?? props.source
  return [detail.page_no != null ? '第 ' + detail.page_no + ' 页' : '', detail.heading_path].filter(Boolean).join(' · ')
})

async function load() {
  current?.abort()
  const controller = new AbortController()
  current = controller
  loading.value = true
  error.value = ''
  try {
    chunk.value = await request('getChunk', props.source.chunk_id, { signal: controller.signal })
  } catch (problem) {
    if (!controller.signal.aborted) error.value = problem instanceof Error ? problem.message : '原文定位失败'
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

onMounted(() => { if (!props.snapshot) void load() })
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
    <div class="kb-chunk">
      <h3>{{ chunk?.doc_title || source.doc_title }}</h3>
      <p class="excerpt-muted">{{ location }}</p>
      <p v-if="loading" class="excerpt-muted" role="status">正在定位原文…</p>
      <div v-else-if="error" role="alert" class="excerpt-error">
        {{ error }} <button type="button" @click="load">重试</button>
      </div>
      <p v-if="chunk?.previous_context" class="kb-chunk-context">{{ chunk.previous_context }}</p>
      <blockquote v-if="chunk?.content || source.snippet">{{ chunk?.content || source.snippet }}</blockquote>
      <p v-if="chunk?.next_context" class="kb-chunk-context">{{ chunk.next_context }}</p>
      <p v-if="snapshot" class="excerpt-muted">共享时保存的引用片段</p>
    </div>
  </ElDialog>
</template>

<style scoped>
.kb-chunk { display: grid; gap: 0.56rem; }
.kb-chunk h3 { color: var(--color-ink); font-size: 1rem; font-weight: 700; }
.kb-chunk blockquote { padding: 0.6rem 0.68rem; border-left: 3px solid var(--color-accent); background: var(--color-wash); color: var(--color-ink); line-height: 1.66; white-space: pre-wrap; overflow-wrap: anywhere; }
.kb-chunk-context, .excerpt-muted { color: var(--color-muted); font-size: 0.81rem; }
.excerpt-error { color: var(--color-danger); font-size: 0.81rem; }
.excerpt-error button { margin-left: 0.4rem; text-decoration: underline; }
</style>
