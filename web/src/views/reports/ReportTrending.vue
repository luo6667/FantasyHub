<script setup lang="ts">
import { vImageReveal } from '../../composables/visualFeedback'
import FilterStrip from '../../components/FilterStrip.vue'
import { vSegment } from '../../composables/segmentRail'
import { ArrowRight, GitFork, Sparkles, Star } from '@lucide/vue'
import { computed, ref } from 'vue'
import type { TrendingRepo } from '../../types/reports'
import { compactCount, formatCount, githubMark, isAiProject, projectMark, webHref } from './presentation'
import ReportSparkline from './ReportSparkline.vue'

const props = defineProps<{ repos: TrendingRepo[] }>()
const filter = ref('all')
const expanded = ref(false)

const ranked = computed(() => [...props.repos]
  .sort((first, second) => second.delta_stars - first.delta_stars)
  .map((item, index) => ({ item, rank: index + 1 })))
const filters = computed(() => {
  const languages = new Set(props.repos.map(({ lang }) => lang).filter(Boolean))
  const ordered = ['TypeScript', 'Python', 'Go'].filter((language) => languages.delete(language))
  return [
    { key: 'all', label: '全部' },
    ...[...ordered, ...languages].map((language) => ({ key: language, label: language })),
    ...(props.repos.some(isAiProject) ? [{ key: 'ai', label: 'AI / ML' }] : []),
  ]
})
const matching = computed(() => ranked.value.filter(({ item }) => filter.value === 'all' ||
  (filter.value === 'ai' ? isAiProject(item) : item.lang === filter.value)))
const visible = computed(() => expanded.value ? matching.value : matching.value.slice(0, 5))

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
    <p v-else class="report-empty">这个方向暂无精选项目。</p>
    <button v-if="matching.length > 5" type="button" class="report-panel-more report-link" @click="expanded = !expanded">
      {{ expanded ? '收起' : '查看全部 ' + matching.length + ' 个项目' }} <ArrowRight :size="14" aria-hidden="true" />
    </button>
  </section>
</template>
