<script setup lang="ts">
import { spotlightMove } from '../../composables/visualFeedback'
import { ArrowRight, CalendarDays, GitPullRequest, Sparkles, Star } from '@lucide/vue'
import { computed } from 'vue'
import type { ReportIssue, ReportMetrics, WeeklyReport } from '../../types/reports'
import { compactCount, githubMark, isCurrentIssue, issueDates } from './presentation'
import ReportSparkline from './ReportSparkline.vue'

const props = defineProps<{ report?: WeeklyReport; issues: ReportIssue[]; generating: boolean }>()
defineEmits<{ history: []; generate: []; summary: []; refresh: [] }>()

type Metric = keyof ReportMetrics['week_over_week']
const metrics = [
  { key: 'github_count', label: 'GitHub 上榜项目' },
  { key: 'new_stars', label: '新增 Stars', icon: Star },
  { key: 'news_count', label: 'AI 资讯', icon: Sparkles, unit: '条' },
  { key: 'pr_alerts', label: 'PR 监控提醒', icon: GitPullRequest, unit: '条' },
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

const current = computed(() => !props.report || isCurrentIssue(props.report))
function change(type: Metric) {
  return props.report?.metrics.week_over_week[type]
}
</script>

<template>
  <div class="report-hero" :class="{ 'report-hero-solo': !report }">
    <header class="report-intro">
      <p class="report-kicker mono-meta">ISSUE <span v-if="report">{{ String(report.issue_no).padStart(3, '0') }} · {{ report.issue_key.replace('-', ' ') }}</span></p>
      <div class="report-title-line">
        <h1 id="page-title">{{ current ? '本周热点报告' : '热点周报' }}</h1>
        <div v-if="report" class="report-issue-meta">
          <span class="report-period"><CalendarDays :size="15" aria-hidden="true" />{{ issueDates(report) }}</span>
          <span class="report-issue-tag">第 {{ report.issue_no }} 期</span>
        </div>
      </div>
      <p class="report-intro-copy">GitHub 开源趋势 × AI 前沿动态 × PR 监控，<br class="report-intro-break" />一周值得关注的变化，都在这里。</p>
      <div class="report-intro-actions">
        <button type="button" class="report-link" @click="$emit('history')">查看往期 <ArrowRight :size="14" aria-hidden="true" /></button>
        <button type="button" class="report-button report-primary" :disabled="generating" @click="$emit('generate')">
          <Sparkles :size="14" aria-hidden="true" />{{ generating ? '正在生成…' : '生成本周报告' }}
        </button>
        <button v-if="generating" type="button" class="report-link" @click="$emit('refresh')">刷新进度</button>
      </div>
    </header>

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
          :tone="metric.key === 'news_count' ? 'green' : 'gold'"
        />
      </div>
    </section>
  </div>
</template>
