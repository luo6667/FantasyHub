<script setup lang="ts">
import { AlertTriangle, ArrowRight, CircleCheck, LoaderCircle, Star } from '@lucide/vue'
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import ChartLoading from '../../components/ChartLoading.vue'
import { useTheme } from '../../composables/useTheme'
import type { Citation, ConversationMessage, KnowledgeStats, ReviewAction } from '../../types/knowledge'
import DocumentMark from '../../components/DocumentMark.vue'
import { citationLocation, sourceType } from './presentation'

const KnowledgeChart = defineAsyncComponent({ loader: () => import('../../components/WorkbenchChart.vue'), loadingComponent: ChartLoading })

const { theme } = useTheme()
const chartAccent = computed(() => theme.value === 'dark' ? '#ff865c' : '#a74724')
const props = defineProps<{
  answer?: ConversationMessage
  messages: ConversationMessage[]
  suggestions?: KnowledgeStats
  selected: string[]
  streaming: boolean
  busy: boolean
}>()

defineEmits<{
  cite: [citation: Citation]
  review: [action: ReviewAction]
  document: [id: string]
  prompt: [question: string]
  refresh: []
}>()

const result = computed(() => props.answer?.review_result)
const passed = computed(() => props.answer?.review_status === 'approved')
const needsEdit = computed(() => props.answer?.review_status === 'needs_edit')
const pending = computed(() => props.answer?.review_status === 'pending')
const consistency = computed(() => result.value ? { pass: '通过', warning: '需复核', fail: '存在不一致' }[result.value.consistency] : '')
const allVerified = computed(() => result.value && result.value.citation_total > 0 &&
  result.value.citation_verified === result.value.citation_total)

const displayedScore = ref(0)
watch(() => result.value?.score, (score, _prior, cleanup) => {
  const target = score ?? 0
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) { displayedScore.value = target; return }
  const start = performance.now()
  let frame = 0
  function update(now: number) {
    const progress = Math.min(1, (now - start) / 500)
    displayedScore.value = Math.round(target * (1 - (1 - progress) ** 3))
    if (progress < 1) frame = requestAnimationFrame(update)
  }
  displayedScore.value = 0
  frame = requestAnimationFrame(update)
  cleanup(() => cancelAnimationFrame(frame))
}, { immediate: true })

const scoreOption = computed(() => ({
  animation: false,
  series: [{
    type: 'gauge',
    startAngle: 220, endAngle: -40, min: 0, max: 100, radius: '97%', center: ['50%', '54%'],
    axisLine: { lineStyle: { width: 8, color: [[1, theme.value === 'dark' ? '#343438' : '#e3e0da']] } },
    progress: { show: true, width: 8, roundCap: true, itemStyle: { color: chartAccent.value } },
    pointer: { show: false }, axisTick: { show: false }, splitLine: { show: false }, axisLabel: { show: false },
    title: { show: false }, detail: { show: false }, data: [{ value: displayedScore.value }],
  }],
}))

const questions = computed(() => props.messages.filter(({ role }) => role === 'user').length)
const cited = computed(() => new Set(props.messages.flatMap((message) => message.citations.map(({ doc_id }) => doc_id))).size)
const timings = computed(() => props.messages.filter(({ latency_ms }) => latency_ms > 0).map(({ latency_ms }) => latency_ms))
const average = computed(() => timings.value.length
  ? (timings.value.reduce((sum, value) => sum + value, 0) / timings.value.length / 1000).toFixed(1) + 's' : '—')
const trend = computed(() => ({
  animation: false,
  grid: { left: 4, right: 4, top: 7, bottom: 17 },
  tooltip: { trigger: 'axis', valueFormatter: (value: unknown) => String(value) + ' ms' },
  xAxis: {
    type: 'category', boundaryGap: false,
    data: timings.value.slice(-5).map((_, index, points) => '第 ' + (timings.value.length - points.length + index + 1) + ' 次'),
    axisTick: { show: false }, axisLine: { show: false }, axisLabel: { color: theme.value === 'dark' ? '#aaa9ad' : '#68655f', fontSize: 10 },
  },
  yAxis: { type: 'value', show: false, min: 0 },
  series: [{
    type: 'line', data: timings.value.slice(-5), smooth: 0.32, symbolSize: 5, itemStyle: { color: chartAccent.value },
    lineStyle: { width: 1.5, color: chartAccent.value },
    areaStyle: { color: { type: 'linear', x: 0, y: 0, x2: 0, y2: 1, colorStops: [{ offset: 0, color: chartAccent.value + '44' }, { offset: 1, color: chartAccent.value + '0a' }] } },
  }],
}))
</script>

<template>
  <aside class="kb-review-column" aria-label="回答评审与会话统计">
    <section class="kb-panel kb-review" aria-labelledby="kb-review-title">
      <header class="kb-panel-header">
        <h2 id="kb-review-title">评审卡片</h2>
        <span v-if="passed || needsEdit || pending" class="kb-count" :data-review="answer?.review_status">
          {{ passed ? '已通过' : needsEdit ? '需要修改' : '核查中' }}
        </span>
      </header>

      <div v-if="streaming || pending" class="kb-review-placeholder" role="status">
        <LoaderCircle :size="20" class="kb-spinner" aria-hidden="true" />
        <div>
          <strong>{{ streaming ? '等待回答完成' : '核查中' }}</strong>
          <p>{{ streaming ? '回答完成后将自动核查引用与事实一致性。' : '正在核查引用定位与事实一致性。' }}</p>
          <button v-if="pending && !streaming" class="kb-plain kb-accent" type="button" @click="$emit('refresh')">刷新评审</button>
        </div>
      </div>
      <div v-else-if="result" class="kb-review-body">
        <div class="kb-score">
          <div class="kb-score-ring">
            <KnowledgeChart class="kb-gauge" :option="scoreOption" :label="'可信度 ' + result.score + ' 分，满分 100'" />
            <div class="kb-score-number" aria-hidden="true"><strong>{{ displayedScore }}</strong><span>可信度</span></div>
          </div>
          <div class="kb-score-copy">
            <div><h3>回答质量</h3><span class="kb-stars" aria-hidden="true">
              <Star v-for="star in 5" :key="star" :size="12" :fill="star * 20 - 10 <= result.score ? 'currentColor' : 'none'" />
            </span></div>
            <p>基于 {{ result.citation_total }} 条引用核查</p>
            <p v-if="allVerified" class="kb-pass-note"><CircleCheck :size="14" aria-hidden="true" /> 引用均可定位原文</p>
          </div>
        </div>
        <dl class="kb-review-checks">
          <div>
            <dt><component :is="allVerified ? CircleCheck : AlertTriangle" :class="allVerified ? 'kb-pass' : 'kb-warn'" :size="16" /> 引用完整性</dt>
            <dd>{{ result.citation_verified }} / {{ result.citation_total }} 已验证</dd>
          </div>
          <div>
            <dt><component :is="result.consistency === 'pass' ? CircleCheck : AlertTriangle" :class="result.consistency === 'pass' ? 'kb-pass' : 'kb-warn'" :size="16" /> 事实一致性</dt>
            <dd>{{ consistency }}</dd>
          </div>
          <div v-if="result.warnings.length">
            <dt><AlertTriangle class="kb-warn" :size="16" /> 表述需复核</dt>
            <dd>{{ result.warnings.length }} 条</dd>
          </div>
        </dl>
        <ul v-if="result.warnings.length" class="kb-review-notes">
          <li v-for="(warning, index) in result.warnings" :key="index">{{ warning.claim }}</li>
        </ul>
        <p v-else class="kb-review-notes">{{ result.summary }}</p>
        <div class="kb-review-actions">
          <button type="button" class="kb-button kb-primary" :disabled="busy || passed" @click="$emit('review', 'approve')">标记通过</button>
          <button type="button" class="kb-button" :disabled="busy || needsEdit" @click="$emit('review', 'needs_edit')">需要修改</button>
        </div>
      </div>
      <div v-else class="kb-review-placeholder kb-muted">{{ answer?.review_status === 'failed' ? '这条回答的评审失败了。' : '完成问答后将在这里显示评审。' }}</div>
    </section>

    <section v-if="answer?.citations.length" class="kb-panel kb-check-panel" aria-labelledby="kb-citation-title">
      <div class="kb-section-heading">
        <h2 id="kb-citation-title">引用核查</h2>
        <span class="kb-muted">{{ answer.citations.length }} 条</span>
      </div>
      <button v-for="citation in answer.citations" :key="citation.num" type="button" class="kb-check-source" @click="$emit('cite', citation)">
        <DocumentMark :kind="sourceType(citation.doc_title)" />
        <span><strong>{{ citation.doc_title }}</strong><small>{{ citationLocation(citation) || '引用 ' + citation.num }}</small></span>
        <component :is="allVerified ? CircleCheck : ArrowRight" :class="{ 'kb-pass': allVerified }" :size="16" aria-hidden="true" />
      </button>
    </section>

    <section class="kb-panel kb-session" aria-labelledby="kb-session-title">
      <h2 id="kb-session-title">本次会话</h2>
      <dl class="kb-session-stats">
        <div><dt>提问</dt><dd>{{ questions }} 次</dd></div>
        <div><dt>引用文档</dt><dd>{{ cited }} 篇</dd></div>
        <div><dt>平均用时</dt><dd>{{ average }}</dd></div>
      </dl>
      <KnowledgeChart v-if="timings.length > 1" class="kb-trend" :option="trend" label="最近五次问答用时趋势" />
    </section>

    <section v-if="suggestions?.related_documents.length || suggestions?.related_keywords.length" class="kb-panel kb-recommend" aria-labelledby="kb-recommend-title">
      <h2 id="kb-recommend-title">相关推荐</h2>
      <button
        v-for="document in suggestions.related_documents"
        :key="document.id"
        type="button"
        class="kb-related-document"
        :aria-pressed="selected.includes(document.id)"
        @click="$emit('document', document.id)"
      >
        <ArrowRight :size="13" aria-hidden="true" />
        <span>{{ document.title }}</span>
        <CircleCheck v-if="selected.includes(document.id)" class="kb-pass" :size="15" aria-hidden="true" />
      </button>
      <div class="kb-keywords">
        <button v-for="keyword in suggestions.related_keywords" :key="keyword" type="button" @click="$emit('prompt', '请解释 ' + keyword + '，并给出知识库引用。')">{{ keyword }}</button>
      </div>
    </section>
  </aside>
</template>
