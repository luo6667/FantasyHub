<script setup lang="ts">
import { spotlightMove } from '../../composables/visualFeedback'
import { ArrowRight, Sparkles, Star } from '@lucide/vue'
import { computed } from 'vue'
import type { ReportIssue, ReportMetrics, WeeklyReport } from '../../types/reports'
import { compactCount, githubMark } from './presentation'
import ReportKeywords from './ReportKeywords.vue'
import ReportSparkline from './ReportSparkline.vue'
import ReportStreaks from './ReportStreaks.vue'

const props = defineProps<{ report?: WeeklyReport; issues: ReportIssue[] }>()
defineEmits<{ summary: [] }>()

type Metric = keyof ReportMetrics['week_over_week']
const metrics = [
  { key: 'github_count', label: 'GitHub 上榜项目' },
  { key: 'new_stars', label: '新增 Stars', icon: Star },
] as const

const periods = computed(() => {
  const report = props.report
  if (!report) return []
  const start = Date.parse(report.period_start)
  const week = 7 * 86_400_000
  if (report.metrics.sparklines.github_count.length === 7) {
    return Array.from({ length: 7 }, (_, i) => new Date(start - (6 - i) * week).toISOString().slice(0, 10))
  }
  return [...props.issues.filter(issue => issue.status === 'ready' && issue.period_start < report.period_start &&
    Date.parse(issue.period_start) >= start - 6 * week).map(issue => issue.period_start).sort(), report.period_start]
})

function change(type: Metric) {
  return props.report?.metrics.week_over_week[type]
}
</script>

<template>
  <aside class="report-sidebar" aria-label="周报导读和数据">
    <section v-if="report" class="report-summary report-panel" @pointermove="spotlightMove" aria-labelledby="report-summary-title">
      <h2 id="report-summary-title"><Sparkles :size="17" aria-hidden="true" />编辑导读</h2>
      <p>{{ report.ai_summary || '本期摘要正在生成。' }}</p>
      <button v-if="report.ai_summary" type="button" class="report-link" @click="$emit('summary')">
        阅读完整摘要 <ArrowRight :size="15" aria-hidden="true" />
      </button>
    </section>

    <section v-if="report" class="report-kpis report-panel" aria-label="本期指标">
      <div v-for="metric in metrics" :key="metric.key" class="report-kpi">
        <component v-if="'icon' in metric" :is="metric.icon" :size="22" aria-hidden="true" class="report-kpi-icon" />
        <img v-else :src="githubMark" alt="" class="report-kpi-icon" width="22" height="22" />
        <dl>
          <dt>{{ metric.label }}</dt>
          <dd>{{ compactCount(report.metrics[metric.key]) }} <small v-if="'unit' in metric">{{ metric.unit }}</small></dd>
        </dl>
        <p v-if="change(metric.key) !== undefined" class="report-kpi-change" :data-change="Math.sign(change(metric.key) ?? 0)">
          <span aria-hidden="true">{{ (change(metric.key) ?? 0) > 0 ? '↑' : (change(metric.key) ?? 0) < 0 ? '↓' : '—' }}</span>
          {{ Math.abs(change(metric.key) ?? 0) }}% <span class="report-kpi-relative">环比</span>
        </p>
        <ReportSparkline
          :values="report.metrics.sparklines[metric.key]"
          :periods="periods"
          :label="metric.label + '各期趋势'"
        />
      </div>
    </section>
    <ReportKeywords v-if="report" class="report-panel" :keywords="report.keyword_trends" />
    <ReportStreaks v-if="report" :report="report" />
  </aside>
</template>
