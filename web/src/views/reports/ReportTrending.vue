<script setup lang="ts">
import ListPager from '../../components/ListPager.vue'
import { useServerPage } from '../../composables/useServerPage'
import { vImageReveal } from '../../composables/visualFeedback'
import FilterStrip from '../../components/FilterStrip.vue'
import { vSegment } from '../../composables/segmentRail'
import { ArrowRight, GitFork, Sparkles, Star } from '@lucide/vue'
import { computed, ref } from 'vue'
import { ElInput } from 'element-plus'
import 'element-plus/es/components/input/style/css'
import { request } from '../../api'
import { compactCount, formatCount, githubMark, projectMark, webHref } from './presentation'
import ReportSparkline from './ReportSparkline.vue'

const props = defineProps<{ issue: string; languages: string[]; hasAi: boolean }>()
const filter = ref('all')
const expanded = ref(false)
const query = ref('')
const filters = computed(() => {
  const languages = new Set(props.languages)
  const ordered = ['TypeScript', 'Python', 'Go'].filter((language) => languages.delete(language))
  return [
    { key: 'all', label: '全部' },
    ...[...ordered, ...languages].map((language) => ({ key: language, label: language })),
    ...(props.hasAi ? [{ key: 'ai', label: 'AI / ML' }] : []),
  ]
})
const loadPage = (size: number, ready: () => boolean) => useServerPage(
  (params, signal) => request('trendingPage', { ...params, issue: props.issue, language: filter.value }, { signal }),
  { size, ready, query: () => query.value, filters: () => filter.value },
)
const preview = loadPage(5, () => !expanded.value)
const full = loadPage(20, () => expanded.value)
const { page, pages: pageCount } = full
const visible = computed(() => (expanded.value ? full : preview).rows.value)
const total = computed(() => (expanded.value ? full : preview).total.value)
const loading = computed(() => (expanded.value ? full : preview).loading.value)
function choose(key: string) {
  filter.value = key
  expanded.value = false
}
</script>

<template>
  <section class="report-panel report-trending" aria-labelledby="report-trending-title">
    <header class="report-panel-heading report-trending-heading">
      <div class="report-heading-text">
        <img class="report-section-mark" :src="githubMark" alt="" width="36" height="36" />
        <div>
          <h2 id="report-trending-title">GitHub Trending 本周精选</h2>
          <p>按本期 Star 增量排序</p>
        </div>
      </div>
      <FilterStrip>
      <div v-segment class="report-trend-filters" role="group" aria-label="筛选热门项目语言和方向">
        <button v-for="item in filters" :key="item.key" type="button" :aria-pressed="filter === item.key" @click="choose(item.key)">
          {{ item.label }}
        </button>
      </div>
      </FilterStrip>
    </header>

    <ElInput v-model="query" aria-label="搜索热门项目" placeholder="搜索热门项目…" clearable />
    <ol v-if="visible.length" class="report-trend-list">
      <li v-for="{ item, rank } in visible" :key="item.url" class="report-trend-row" :value="rank">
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
            {{ item.delta_stars > 0 ? '+' : '' }}{{ formatCount(item.delta_stars) }} 本期
          </span>
          <div class="report-row-trends">
            <span class="report-forks"><GitFork :size="13" aria-hidden="true" /> {{ compactCount(item.forks) }} <small>Forks</small></span>
            <ReportSparkline :values="item.sparkline" :label="item.name + ' 星标增长趋势'" :tone="rank % 2 === 0 ? 'green' : 'gold'" />
          </div>
        </div>
      </li>
    </ol>
    <p v-else-if="!loading" class="report-empty">这个方向暂无精选项目。</p>
    <ListPager v-if="expanded" v-model="page" :pages="pageCount" label="热门项目分页" />
    <button v-if="total > 5" type="button" class="report-panel-more report-link" @click="page = 1; expanded = !expanded">
      {{ expanded ? '收起' : '查看全部 ' + total + ' 个项目' }} <ArrowRight :size="14" aria-hidden="true" />
    </button>
  </section>
</template>
