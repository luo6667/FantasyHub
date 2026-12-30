<script setup lang="ts">
import { useServerPage } from '../../composables/useServerPage'
import { vImageReveal } from '../../composables/visualFeedback'
import FilterStrip from '../../components/FilterStrip.vue'
import { vSegment } from '../../composables/segmentRail'
import { ArrowRight, GitFork, Sparkles, Star } from '@lucide/vue'
import { computed, ref, shallowRef } from 'vue'
import { ElInput } from 'element-plus'
import 'element-plus/es/components/input/style/css'
import { request } from '../../api'
import type { LiveTrendingPage, PageQuery, TrendingPeriod } from '../../types/rest'
import { compactCount, formatCount, githubMark, projectMark, reportError, webHref } from './presentation'
import { useReportWindow } from './useReportWindow'

const props = defineProps<{ live: boolean; issue?: string; languages: string[]; hasAi: boolean }>()
const period = ref<TrendingPeriod>('weekly')
const filter = ref('all')
const expanded = ref(false)
const expandedHeight = ref<number>()
const query = ref('')
const metadata = shallowRef<LiveTrendingPage>()
const filters = computed(() => {
  const languages = new Set(props.live ? metadata.value?.languages ?? [] : props.languages)
  const ordered = ['TypeScript', 'Python', 'Go'].filter((language) => languages.delete(language))
  return [
    { key: 'all', label: '全部' },
    ...[...ordered, ...languages].map((language) => ({ key: language, label: language })),
    ...((props.live ? metadata.value?.has_ai : props.hasAi) ? [{ key: 'ai', label: 'AI / ML' }] : []),
  ]
})
const loadPage = (size: number, ready: () => boolean, all = false) => {
  const loadedPeriod = ref<TrendingPeriod>()
  const list = useServerPage(
    async (params, signal) => {
      const requestedPeriod = period.value
      const language = filter.value
      const issue = props.issue
      async function fetchRows(query: PageQuery) {
        if (!props.live) return request('trendingPage', { ...query, issue: issue ?? '', language }, { signal })
        const result = await request('liveTrendingPage', { ...query, period: requestedPeriod, issue, language }, { signal })
        if (!signal.aborted && query.page === 1) metadata.value = result
        return result
      }
      const first = await fetchRows(params)
      const items = [...first.items]
      if (all) {
        for (let page = 2; page <= Math.ceil(first.total / size); page++) {
          const next = await fetchRows({ ...params, page })
          if (next.page !== page) break
          items.push(...next.items)
        }
      }
      if (!signal.aborted) loadedPeriod.value = requestedPeriod
      return all ? { ...first, items, total: items.length } : first
    },
    { size, ready, query: () => query.value, filters: () => [filter.value, period.value], revision: () => props.issue },
  )
  return { ...list, loadedPeriod }
}
const preview = loadPage(5, () => !expanded.value)
const full = loadPage(100, () => expanded.value, true)
const active = computed(() => expanded.value ? full : preview)
const matchedPeriod = computed(() => !props.live || active.value.loadedPeriod.value === period.value)
const visible = computed(() => matchedPeriod.value ? active.value.rows.value : [])
const total = computed(() => matchedPeriod.value ? active.value.total.value : 0)
const loading = computed(() => active.value.loading.value)
const problem = computed(() => active.value.error.value)
const { viewport, range, measureRow: vMeasureRow, onScroll } = useReportWindow(() => visible.value, () => expanded.value)
const fetchedAt = computed(() => metadata.value
  ? new Date(metadata.value.fetched_at).toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })
  : '')
function toggleExpanded() {
  if (!expanded.value) expandedHeight.value = viewport.value?.getBoundingClientRect().height
  expanded.value = !expanded.value
}

function choose(key: string) {
  filter.value = key
  expanded.value = false
}
function choosePeriod(next: TrendingPeriod) {
  if (period.value === next) return
  metadata.value = undefined
  period.value = next
  choose('all')
}
</script>

<template>
  <section class="report-panel report-trending" aria-labelledby="report-trending-title">
    <header class="report-panel-heading report-trending-heading">
      <div class="report-heading-text">
        <img class="report-section-mark" :src="githubMark" alt="" width="36" height="36" />
        <div>
          <h1 id="report-trending-title">{{ live ? 'GitHub 热门项目' : 'GitHub 本期热门项目' }}</h1>
          <p v-if="fetchedAt">{{ metadata?.stale ? '上次成功抓取于' : '更新于' }} {{ fetchedAt }}</p>
        </div>
      </div>
      <div class="report-list-tools">
        <div v-if="live" v-segment class="report-trend-filters" role="group" aria-label="热门项目周期">
          <button type="button" :aria-pressed="period === 'weekly'" @click="choosePeriod('weekly')">本周</button>
          <button type="button" :aria-pressed="period === 'monthly'" @click="choosePeriod('monthly')">本月</button>
        </div>
        <ElInput v-model="query" aria-label="搜索热门项目" placeholder="搜索热门项目…" clearable />
      </div>
    </header>
    <div class="report-list-filters">
      <FilterStrip>
        <div v-segment class="report-trend-filters" role="group" aria-label="筛选热门项目语言和方向">
          <button v-for="item in filters" :key="item.key" type="button" :aria-pressed="filter === item.key" @click="choose(item.key)">
            {{ item.label }}
          </button>
        </div>
      </FilterStrip>
      <div class="report-list-actions"><slot name="actions" /></div>
    </div>
    <div ref="viewport" :class="{ 'report-trend-viewport': expanded }"
      :style="{ blockSize: expanded && expandedHeight ? expandedHeight + 'px' : undefined }"
      :tabindex="expanded ? 0 : undefined" :role="expanded ? 'region' : undefined"
      :aria-label="expanded ? '全部热门项目' : undefined" @scroll.passive="onScroll">
      <div v-if="problem" class="report-notice report-error" role="alert">
        <span>{{ reportError(problem, '加载热门项目失败') }}</span>
        <button type="button" class="report-button" @click="active.reload()">重试</button>
      </div>
      <ol v-if="visible.length" class="report-trend-list" :style="{ paddingBlockStart: range.before + 'px', paddingBlockEnd: range.after + 'px' }">
        <li v-for="({ item, rank }, index) in range.items" :key="item.url" v-measure-row="range.start + index"
          :data-window-index="range.start + index" :aria-posinset="range.start + index + 1" :aria-setsize="total"
          class="report-trend-row" :value="rank">
          <div class="report-trend-rank" :aria-label="'第 ' + rank + ' 名'">{{ String(rank).padStart(2, '0') }}</div>
          <div class="report-repo-mark">
            <img v-image-reveal v-if="projectMark(item.url)" :src="projectMark(item.url)" alt="" width="34" height="34" />
            <GitFork v-else :size="22" aria-hidden="true" />
          </div>
          <div class="report-trend-details">
            <div class="report-repo-heading">
              <h3><component :is="webHref(item.url) ? 'a' : 'span'" :href="webHref(item.url)" target="_blank" rel="noopener noreferrer">{{ item.name }}</component></h3>
              <span v-if="item.lang" class="report-tag report-language" :data-lang="item.lang">{{ item.lang }}</span>
              <span v-for="tag in item.tags.slice(0, 2)" :key="tag" class="report-tag">{{ tag }}</span>
            </div>
            <p class="report-trend-desc">{{ item.desc }}</p>
            <p v-if="item.ai_comment" class="report-comment">
              <Sparkles :size="16" aria-hidden="true" /> <strong>AI 点评</strong>
              <span>{{ item.ai_comment }}</span>
            </p>
          </div>
          <div class="report-trend-numbers">
            <div class="report-star-total"><Star :size="18" aria-hidden="true" /> {{ compactCount(item.stars) }}</div>
            <span class="report-star-delta" :data-change="Math.sign(item.delta_stars)">
              {{ item.delta_stars > 0 ? '+' : '' }}{{ formatCount(item.delta_stars) }} {{ live ? (period === 'monthly' ? '本月' : '本周') : '本期' }}
            </span>
            <span class="report-forks"><GitFork :size="13" aria-hidden="true" /> {{ compactCount(item.forks) }} <small>Forks</small></span>
          </div>
        </li>
      </ol>
      <p v-else-if="loading" class="report-empty" role="status">正在加载热门项目…</p>
      <p v-else-if="!problem" class="report-empty">这个方向暂无热门项目。</p>
    </div>
    <button v-if="expanded || total > 5" type="button" class="report-panel-more report-link" :aria-expanded="expanded" @click="toggleExpanded">
      {{ expanded ? '收起' : '查看全部 ' + total + ' 个项目' }} <ArrowRight :size="14" aria-hidden="true" />
    </button>
  </section>
</template>
