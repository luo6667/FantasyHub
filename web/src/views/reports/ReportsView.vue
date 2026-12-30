<script setup lang="ts">
import ListPager from '../../components/ListPager.vue'
import { useServerPage } from '../../composables/useServerPage'
import { ElButton, ElDialog, ElInput } from 'element-plus'
import { CalendarDays } from '@lucide/vue'
import 'element-plus/es/components/dialog/style/css'
import { computed, ref } from 'vue'
import { request } from '../../api'
import { formatPeriodDay, isCurrentIssue, issueDates, issueStatus, reportError } from './presentation'
import ReportHero from './ReportHero.vue'
import ReportTrending from './ReportTrending.vue'
import { useReports } from './useReports'
import './reports.css'

const {
  report, issues, selectedKey, loading, loadError, generating, generationError,
  select, refresh, generate,
} = useReports()
const historyOpen = ref(false)
const summaryOpen = ref(false)
const currentReportKey = computed(() => report.value && isCurrentIssue(report.value) ? report.value.issue_key : undefined)
const liveTrending = computed(() => !selectedKey.value || Boolean(currentReportKey.value))

function selectIssue(key: string) {
  historyOpen.value = false
  select(key)
}

const historyQuery = ref('')
const { page: issuePage, pages: issuePageCount, rows: visibleIssues, error: issuesProblem, reload: reloadIssuePage } = useServerPage(
  (params, signal) => request('reportPage', params, { signal }),
  { ready: () => historyOpen.value, query: () => historyQuery.value },
)
</script>

<template>
  <div class="reports-page">
    <div v-if="loadError || generationError" class="report-notice report-error" role="alert">
      <span>{{ loadError || generationError }}</span>
      <button type="button" class="report-button" @click="loadError ? refresh() : generate()">重试</button>
    </div>
    <p v-else-if="generating || report?.status === 'generating'" class="report-notice" role="status">周报生成中，完成后会自动刷新。</p>
    <p v-else-if="report?.status === 'failed'" class="report-notice report-error" role="alert">本期周报生成失败。</p>

    <div v-if="report || liveTrending" class="report-layout" :class="{ 'report-layout-with-sidebar': report }">
      <ReportTrending :key="liveTrending ? 'live' : report?.issue_key" :live="liveTrending"
        :issue="liveTrending ? currentReportKey : report?.issue_key"
        :languages="report?.project_languages ?? []" :has-ai="report?.has_ai_projects ?? false">
        <template #actions>
          <span v-if="report" class="report-period" :title="issueDates(report)">
            <CalendarDays :size="14" aria-hidden="true" />
            <time :datetime="report.period_start">{{ formatPeriodDay(report.period_start) }}</time>
            <span>–</span>
            <time :datetime="report.period_end">{{ formatPeriodDay(report.period_end) }}</time>
          </span>
          <button type="button" class="report-link" @click="historyOpen = true">查看往期</button>
          <ElButton class="report-button report-primary" :disabled="Boolean(generating)" @click="generate">
            {{ generating ? '正在生成…' : '生成本周报告' }}
          </ElButton>
          <button v-if="generating" type="button" class="report-link" @click="refresh">刷新进度</button>
        </template>
      </ReportTrending>
      <ReportHero v-if="report" :issues="issues" :report="report" @summary="summaryOpen = true" />
    </div>
    <p v-if="!report && !liveTrending && loading" class="report-panel report-empty loading-placeholder" role="status">正在加载周报…</p>
    <p v-else-if="!report && !liveTrending && !loadError && !generating" class="report-panel report-empty">暂无热点周报。</p>

    <ElDialog v-model="historyOpen" title="往期周报" width="min(34rem, calc(100vw - 2rem))" append-to-body>
      <ElInput v-model="historyQuery" aria-label="搜索往期周报" placeholder="搜索期号…" clearable />
      <div v-if="issuesProblem" class="report-notice report-error" role="alert">
        <span>{{ reportError(issuesProblem, '往期周报加载失败') }}</span> <button type="button" class="report-button" @click="reloadIssuePage">重试</button>
      </div>
      <p v-else-if="!visibleIssues.length" class="report-muted">暂无可查看的期数。</p>
      <ul v-if="visibleIssues.length" class="report-history">
        <li v-for="issue in visibleIssues" :key="issue.issue_key">
          <button type="button" :aria-current="report?.issue_key === issue.issue_key" @click="selectIssue(issue.issue_key)">
            <strong>第 {{ issue.issue_no }} 期</strong>
            <span>{{ issue.issue_key }} · {{ issueDates(issue) }}</span>
            <small>{{ issueStatus(issue.status) }}</small>
          </button>
        </li>
      </ul>
      <ListPager v-model="issuePage" :pages="issuePageCount" label="往期周报分页" />
    </ElDialog>

    <ElDialog v-model="summaryOpen" title="AI 摘要" width="min(35rem, calc(100vw - 2rem))" append-to-body>
      <div v-if="report" class="report-summary-dialog">
        <p class="report-muted">第 {{ report.issue_no }} 期 · {{ issueDates(report) }}</p>
        <p>{{ report.ai_summary }}</p>
      </div>
    </ElDialog>
  </div>
</template>
