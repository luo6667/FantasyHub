<script setup lang="ts">
import { ArrowUpRight, ChevronLeft, ChevronRight, PanelRightClose } from '@lucide/vue'
import { computed, ref, shallowRef, watch } from 'vue'
import { request } from '../../api'
import { AsyncChart as KnowledgeChart } from '../../components/asyncChart'
import { chartTooltip, useChartColors } from '../../composables/useChartColors'
import type { Citation, ConversationMessage, KnowledgeChunk, KnowledgeDocument } from '../../types/knowledge'
import { citationLocation, explain } from './presentation'

const props = defineProps<{
  messages: ConversationMessage[]
  citations: Citation[]
  source?: Citation
  documents: KnowledgeDocument[]
  open: boolean
}>()

const emit = defineEmits<{ cite: [citation: Citation]; collapse: [] }>()
const tab = defineModel<'overview' | 'citation'>('tab', { required: true })
const tabs = [
  { id: 'overview', label: '概览' },
  { id: 'citation', label: '引用详情' },
] as const
const colors = useChartColors()
const sourceIndex = computed(() => props.citations.findIndex(source => source.chunk_id === props.source?.chunk_id))
function moveCitation(offset: number) {
  if (sourceIndex.value < 0) return
  const next = props.citations[sourceIndex.value + offset]
  if (next) emit('cite', next)
}
const preview = computed(() => props.source ?? props.citations[0])
const chunk = shallowRef<KnowledgeChunk>()
const loading = ref(false)
const error = ref('')
const retry = ref(0)
const body = ref<HTMLDivElement>()
const chunkId = computed(() => props.open && tab.value === 'citation' ? props.source?.chunk_id : undefined)

watch([chunkId, retry], async ([id], _, onCleanup) => {
  chunk.value = undefined
  error.value = ''
  loading.value = Boolean(id)
  if (!id) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    chunk.value = await request('getChunk', id, { signal: controller.signal })
  } catch (problem) {
    if (!controller.signal.aborted) error.value = explain(problem, '无法读取引用正文')
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
})

watch([tab, chunkId], () => { if (body.value) body.value.scrollTop = 0 })

const originalUrl = computed(() => {
  const address = props.documents.find(doc => doc.id === props.source?.doc_id)?.source_url
  if (!address) return undefined
  try {
    const url = new URL(address)
    if (['http:', 'https:'].includes(url.protocol) && url.hostname && !url.username && !url.password) return url.href
  } catch {
    return undefined
  }
})

function moveTab(event: KeyboardEvent) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key) ||
      event.altKey || event.ctrlKey || event.metaKey) return
  event.preventDefault()
  const next = event.key === 'Home' ? 'overview' : event.key === 'End' ? 'citation'
    : tab.value === 'overview' ? 'citation' : 'overview'
  tab.value = next
  document.getElementById('kb-tab-' + next)?.focus()
}

const questions = computed(() => props.messages.filter(({ role }) => role === 'user').length)
const cited = computed(() => new Set(props.messages.flatMap((message) => message.citations.map(({ doc_id }) => doc_id))).size)
const timings = computed(() => props.messages.filter(({ latency_ms }) => latency_ms > 0).map(({ latency_ms }) => latency_ms))
const average = computed(() => timings.value.length
  ? (timings.value.reduce((sum, value) => sum + value, 0) / timings.value.length / 1000).toFixed(1) + 's' : '—')
const trend = computed(() => ({
  animation: false,
  grid: { left: 4, right: 4, top: 7, bottom: 17 },
  tooltip: { ...chartTooltip(colors.value), trigger: 'axis', valueFormatter: (value: unknown) => String(value) + ' ms' },
  xAxis: {
    type: 'category', boundaryGap: false,
    data: timings.value.slice(-5).map((_, index, points) => '第 ' + (timings.value.length - points.length + index + 1) + ' 次'),
    axisTick: { show: false }, axisLine: { show: false }, axisLabel: { color: colors.value.muted, fontSize: 10 },
  },
  yAxis: { type: 'value', show: false, min: 0 },
  series: [{
    type: 'line', data: timings.value.slice(-5), smooth: 0.32, symbolSize: 5, itemStyle: { color: colors.value.accent },
    lineStyle: { width: 1.5, color: colors.value.accent },
    areaStyle: { color: { type: 'linear', x: 0, y: 0, x2: 0, y2: 1, colorStops: [{ offset: 0, color: colors.value.accentSoft }, { offset: 1, color: colors.value.accent + '0a' }] } },
  }],
}))
</script>

<template>
  <aside class="kb-review-column" aria-label="会话与引用">
    <div class="kb-right-header">
      <div class="kb-segments kb-review-tabs" role="tablist" aria-label="会话与引用"
        :style="{ '--segment-index': tab === 'overview' ? 0 : 1 }" @keydown="moveTab">
        <button v-for="item in tabs" :id="'kb-tab-' + item.id" :key="item.id" type="button" role="tab"
          :aria-selected="tab === item.id" :tabindex="tab === item.id ? 0 : -1"
          :aria-controls="'kb-tabpanel-' + item.id" @click="tab = item.id">
          {{ item.label }}
        </button>
      </div>
      <button id="kb-close-right" class="kb-icon kb-panel-toggle" type="button" aria-label="收起引用栏"
        title="收起引用栏（⌘]）" aria-keyshortcuts="Meta+]" aria-controls="kb-right-panel" aria-expanded="true" @click="emit('collapse')">
        <PanelRightClose :size="18" aria-hidden="true" />
      </button>
    </div>

    <div ref="body" class="kb-right-scroll" tabindex="0">
      <div v-show="tab === 'overview'" id="kb-tabpanel-overview" role="tabpanel" aria-labelledby="kb-tab-overview"
        :class="{ 'kb-detail-enter': tab === 'overview' }">
        <section aria-labelledby="kb-session-title">
          <h2 id="kb-session-title">会话统计</h2>
          <dl class="kb-session-stats">
            <div><dt>提问</dt><dd>{{ questions }} 次</dd></div>
            <div><dt>引用文档</dt><dd>{{ cited }} 篇</dd></div>
            <div><dt>平均用时</dt><dd>{{ average }}</dd></div>
          </dl>
          <div v-if="timings.length > 1" class="kb-panel kb-trend-panel">
            <KnowledgeChart class="kb-trend" :option="trend" label="最近五次问答用时趋势" />
          </div>
        </section>
        <section class="kb-preview-section" aria-labelledby="kb-preview-title">
          <h2 id="kb-preview-title">引用速览</h2>
          <button v-if="preview" type="button" class="kb-panel kb-preview" @click="emit('cite', preview)">
            <strong>{{ preview.doc_title }} <span class="kb-citation-number">#{{ preview.num }}</span></strong>
            <small v-if="citationLocation(preview)">{{ citationLocation(preview) }}</small>
            <span class="kb-preview-snippet">{{ preview.snippet }}</span>
            <span class="kb-accent">查看引用详情 <ArrowUpRight :size="14" aria-hidden="true" /></span>
          </button>
          <p v-else class="kb-muted kb-side-empty">当前对话还没有引用。</p>
        </section>
      </div>

      <div v-show="tab === 'citation'" id="kb-tabpanel-citation" role="tabpanel" aria-labelledby="kb-tab-citation">
        <nav v-if="source && sourceIndex >= 0" class="kb-citation-pager" aria-label="引用切换">
          <button type="button" class="kb-button" :disabled="sourceIndex === 0" @click="moveCitation(-1)">
            <ChevronLeft :size="15" aria-hidden="true" /> 上一条
          </button>
          <span aria-live="polite" aria-atomic="true">{{ sourceIndex + 1 }}/{{ citations.length }}</span>
          <button type="button" class="kb-button" :disabled="sourceIndex === citations.length - 1" @click="moveCitation(1)">
            下一条 <ChevronRight :size="15" aria-hidden="true" />
          </button>
        </nav>
        <article v-if="source" :key="source.chunk_id" class="kb-panel kb-detail kb-detail-enter">
          <h2>{{ chunk?.doc_title || source.doc_title }} <span class="kb-citation-number">#{{ source.num }}</span></h2>
          <div class="kb-detail-meta">
            <small v-if="citationLocation(source)">{{ citationLocation(source) }}</small>
            <small v-if="Number.isFinite(source.score)">检索分数 {{ source.score.toFixed(4) }}</small>
          </div>
          <p v-if="loading" class="kb-muted" role="status">正在加载引用正文…</p>
          <p v-else-if="error" class="kb-error" role="alert">
            {{ error }} <button type="button" class="kb-plain" @click="retry++">重试</button>
          </p>
          <p v-if="chunk?.previous_context" class="kb-muted">{{ chunk.previous_context }}</p>
          <blockquote v-if="chunk?.content || source.snippet">{{ chunk?.content || source.snippet }}</blockquote>
          <p v-if="chunk?.next_context" class="kb-muted">{{ chunk.next_context }}</p>
          <a v-if="originalUrl" class="kb-button" :href="originalUrl" target="_blank" rel="noopener noreferrer">
            打开原文 <ArrowUpRight :size="15" aria-hidden="true" />
          </a>
        </article>
        <div v-else class="kb-muted kb-side-empty">
          <p>从回答或引用速览中选择一条引用。</p>
          <button v-if="preview" class="kb-button" type="button" @click="emit('cite', preview)">查看最近引用</button>
        </div>
      </div>
    </div>
  </aside>
</template>
