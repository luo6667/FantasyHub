<script setup lang="ts">
import { computed } from 'vue'
import { useChartColors } from '../../composables/useChartColors'
import { keywordOption, ReportChart } from './chartOptions'
import { compactCount } from './presentation'

const props = defineProps<{ keywords: { keyword: string; count: number }[] }>()
const ranked = computed(() => [...props.keywords].sort((a, b) => b.count - a.count))
const colors = useChartColors()
const option = computed(() => keywordOption(ranked.value, colors.value))
const description = computed(() => '关键词热度，' + ranked.value.map(({ keyword, count }) => keyword + ' ' + compactCount(count)).join('，'))
</script>

<template>
  <section class="report-keywords" aria-labelledby="report-keywords-title">
    <div class="report-keywords-heading">
      <h2 id="report-keywords-title">关键词热度</h2>
      <span>来自 GitHub 热门项目</span>
    </div>
    <div v-if="ranked.length" class="report-keyword-scroll" tabindex="0" aria-labelledby="report-keywords-title">
      <div class="report-keyword-plot" :style="{ height: Math.max(4, ranked.length * 1.1 + 0.5) + 'rem' }">
        <ReportChart :option="option" :label="description" />
      </div>
    </div>
    <p v-else class="report-empty">本期暂无关键词。</p>
  </section>
</template>
