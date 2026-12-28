<script setup lang="ts">
import { ElDialog, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/message/style/css'
import { ref } from 'vue'
import type { Recommendation } from '../../types/reports'
import { issueDates, issueStatus, reportError } from './presentation'
import ReportEditorial from './ReportEditorial.vue'
import ReportHero from './ReportHero.vue'
import ReportKeywords from './ReportKeywords.vue'
import ReportRecommendations from './ReportRecommendations.vue'
import ReportTrending from './ReportTrending.vue'
import { useReports } from './useReports'
import './reports.css'

const {
  report, issues, loading, loadError, historyError, generating, generationError,
  saving, recommendations, select, refresh, loadIssues, generate, bookmark,
} = useReports()
const historyOpen = ref(false)
const summaryOpen = ref(false)

function selectIssue(key: string) {
  historyOpen.value = false
  select(key)
}

async function save(item: Recommendation) {
  try {
    await bookmark(item)
    ElMessage.success('已加入收藏 · 参考')
  } catch (error) {
    if (!(error instanceof DOMException && error.name === 'AbortError')) {
      ElMessage.error(reportError(error, '收藏失败，请重试'))
    }
  }
}
</script>

<template>
  <div class="reports-page">
    <ReportHero
      :issues="issues"
      :report="report"
      :generating="Boolean(generating)"
      @history="historyOpen = true"
      @summary="summaryOpen = true"
      @generate="generate"
      @refresh="refresh"
    />

    <div v-if="loadError || generationError" class="report-notice report-error" role="alert">
      <span>{{ loadError || generationError }}</span>
      <button type="button" class="report-button" @click="loadError ? refresh() : generate()">重试</button>
    </div>
    <p v-else-if="generating || report?.status === 'generating'" class="report-notice" role="status">周报生成中，完成后会自动刷新。</p>
    <p v-else-if="report?.status === 'failed'" class="report-notice report-error" role="alert">本期周报生成失败。</p>

    <template v-if="report">
      <div class="report-main-grid" :aria-busy="loading">
        <ReportTrending :key="report.issue_key" :repos="report.trending_repos" />
        <div class="report-aside">
          <ReportRecommendations :key="report.issue_key" :items="recommendations" :saving="saving" @bookmark="save" />
          <ReportKeywords :keywords="report.keyword_trends" />
        </div>
      </div>
      <ReportEditorial :opinions="report.ai_opinions" :news="report.ai_news" />
    </template>
    <p v-else-if="loading" class="report-panel report-empty loading-placeholder" role="status">正在加载周报…</p>
    <p v-else-if="!loadError && !generating" class="report-panel report-empty">暂无热点周报。</p>

    <ElDialog v-model="historyOpen" title="往期周报" width="min(34rem, calc(100vw - 2rem))" append-to-body>
      <div v-if="historyError" class="report-notice report-error" role="alert">
        <span>{{ historyError }}</span> <button type="button" class="report-button" @click="loadIssues">重试</button>
      </div>
      <p v-else-if="!issues.length" class="report-muted">暂无可查看的期数。</p>
      <ul v-if="issues.length" class="report-history">
        <li v-for="issue in issues" :key="issue.issue_key">
          <button type="button" :aria-current="report?.issue_key === issue.issue_key" @click="selectIssue(issue.issue_key)">
            <strong>第 {{ issue.issue_no }} 期</strong>
            <span>{{ issue.issue_key }} · {{ issueDates(issue) }}</span>
            <small>{{ issueStatus(issue.status) }}</small>
          </button>
        </li>
      </ul>
    </ElDialog>

    <ElDialog v-model="summaryOpen" title="AI 摘要" width="min(35rem, calc(100vw - 2rem))" append-to-body>
      <div v-if="report" class="report-summary-dialog">
        <p class="report-muted">第 {{ report.issue_no }} 期 · {{ issueDates(report) }}</p>
        <p>{{ report.ai_summary }}</p>
      </div>
    </ElDialog>
  </div>
</template>
