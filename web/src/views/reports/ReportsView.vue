<script setup lang="ts">
import ListPager from '../../components/ListPager.vue'
import { useServerPage } from '../../composables/useServerPage'
import { ElDialog, ElInput, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/message/style/css'
import { ref, shallowRef } from 'vue'
import { request } from '../../api'
import type { BookmarkCategory } from '../../types/bookmarks'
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
  report, issues, loading, loadError, generating, generationError,
  saving, saved, select, refresh, generate, bookmark,
} = useReports()
const historyOpen = ref(false)
const summaryOpen = ref(false)

function selectIssue(key: string) {
  historyOpen.value = false
  select(key)
}

const pendingBookmark = shallowRef<Recommendation>()
const bookmarkCategories = shallowRef<BookmarkCategory[]>([])
const bookmarkCategory = ref('')
const loadingCategories = ref(false)
const bookmarkError = ref('')

async function chooseCategory(item: Recommendation) {
  if (pendingBookmark.value) return
  pendingBookmark.value = item
  bookmarkCategories.value = []
  bookmarkCategory.value = ''
  bookmarkError.value = ''
  loadingCategories.value = true
  try {
    bookmarkCategories.value = (await request('bookmarkGroups', undefined)).groups
  } catch (error) {
    bookmarkError.value = reportError(error, '加载收藏分类失败')
  } finally {
    loadingCategories.value = false
  }
}

async function save() {
  const item = pendingBookmark.value
  if (!item || !bookmarkCategory.value || saving.has(item.url)) return
  bookmarkError.value = ''
  try {
    await bookmark(item, bookmarkCategory.value)
    pendingBookmark.value = undefined
    ElMessage.success('已加入收藏')
  } catch (error) {
    bookmarkError.value = reportError(error, '收藏失败，请重试')
  }
}
const historyQuery = ref('')
const { page: issuePage, pages: issuePageCount, rows: visibleIssues, error: issuesProblem, reload: reloadIssuePage } = useServerPage(
  (params, signal) => request('reportPage', params, { signal }),
  { ready: () => historyOpen.value, query: () => historyQuery.value },
)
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
        <ReportTrending :key="report.issue_key" :issue="report.issue_key" :languages="report.project_languages ?? []" :has-ai="report.has_ai_projects ?? false" />
        <div class="report-aside">
          <ReportRecommendations :key="report.issue_key" :issue="report.issue_key" :saving="saving" :saved="saved" @bookmark="chooseCategory" />
          <ReportKeywords :keywords="report.keyword_trends" />
        </div>
      </div>
      <ReportEditorial :opinions="report.ai_opinions" :news="report.ai_news" />
    </template>
    <p v-else-if="loading" class="report-panel report-empty loading-placeholder" role="status">正在加载周报…</p>
    <p v-else-if="!loadError && !generating" class="report-panel report-empty">暂无热点周报。</p>

    <ElDialog
      v-if="pendingBookmark"
      :model-value="true"
      title="收藏项目"
      width="min(28rem, calc(100vw - 2rem))"
      :close-on-click-modal="!loadingCategories && !saving.has(pendingBookmark.url)"
      :close-on-press-escape="!loadingCategories && !saving.has(pendingBookmark.url)"
      :show-close="!loadingCategories && !saving.has(pendingBookmark.url)"
      append-to-body
      @update:model-value="(open) => { if (!open) pendingBookmark = undefined }"
    >
      <form class="report-bookmark-form" @submit.prevent="save">
        <p>{{ pendingBookmark.title }}</p>
        <label for="report-bookmark-category">收藏分类</label>
        <select id="report-bookmark-category" v-model="bookmarkCategory" required :disabled="loadingCategories || saving.has(pendingBookmark.url)">
          <option value="" disabled>{{ loadingCategories ? '正在加载分类…' : '请选择分类' }}</option>
          <option v-for="category in bookmarkCategories" :key="category.purpose" :value="category.purpose">{{ category.name }}</option>
        </select>
        <p v-if="bookmarkError" class="report-bookmark-error" role="alert">{{ bookmarkError }}</p>
        <button class="report-button report-primary" type="submit" :disabled="!bookmarkCategory || saving.has(pendingBookmark.url)">保存收藏</button>
      </form>
    </ElDialog>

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
