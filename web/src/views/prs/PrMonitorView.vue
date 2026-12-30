<script setup lang="ts">
import { ArrowUpRight } from '@lucide/vue'
import { ElDialog, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/message/style/css'
import { shallowRef } from 'vue'
import { useRoute } from 'vue-router'
import { queryText } from '../../router/query'
import type { PullRequest } from '../../types/prs'
import PrList from './PrList.vue'
import PrOverviewHero from './PrOverviewHero.vue'
import PrStatusPanels from './PrStatusPanels.vue'
import { prError, prHref, timeAgo } from './presentation'
import { usePrMonitor } from './usePrMonitor'
import './prs.css'

const {
  overview, filter, search, order, orderedRows, page, pages, loading, listError, overviewError,
  syncError, syncing, syncedAt, acknowledging, choose, refresh, sync, checkSync, acknowledge,
} = usePrMonitor()
const feedback = shallowRef<PullRequest>()
const route = useRoute()

async function markRead(pr: PullRequest) {
  try {
    await acknowledge(pr)
    if (feedback.value?.id === pr.id) feedback.value = undefined
    ElMessage.success('反馈已标记为已阅')
  } catch (error) {
    if (!(error instanceof DOMException && error.name === 'AbortError')) {
      ElMessage.error(prError(error, '无法标记为已阅'))
    }
  }
}
</script>

<template>
  <div class="pr-page">
    <PrOverviewHero :overview="overview" :syncing="syncing" :synced-at="syncedAt" @sync="sync" @check="checkSync()" />
    <div v-if="syncError || overviewError" class="pr-notice pr-inline-error" role="alert">
      <span>{{ syncError || overviewError }}</span>
      <button type="button" class="pr-action" @click="syncError ? (syncing ? checkSync() : sync()) : refresh()">重试</button>
    </div>
    <p v-else-if="syncing" class="pr-notice" role="status">正在同步 PR，完成后会更新列表和反馈。</p>

    <div class="pr-main-grid" :class="{ 'pr-main-grid-solo': !overview }">
      <PrList
        v-model:query="search"
        v-model:order="order"
        v-model:page="page" :pages="pages"
        :rows="orderedRows"
        :filter="filter"
        :focused-id="queryText(route.query.focus)"
        :counts="overview?.counts"
        :loading="loading"
        :error="listError"
        :acknowledging="acknowledging"
        @filter="choose"
        @ack="markRead"
        @refresh="refresh"
      />
      <PrStatusPanels
        v-if="overview"
        :overview="overview"
        @show-feedback="feedback = $event"
        @all-feedback="choose('has_feedback', true)"
        @failed-ci="choose('ci_failed', true)"
      />
    </div>

    <ElDialog
      v-if="feedback"
      :model-value="true"
      title="PR 反馈"
      width="min(33rem, calc(100vw - 2rem))"
      append-to-body
      @update:model-value="(open) => { if (!open) feedback = undefined }"
    >
      <div class="pr-feedback-dialog">
        <p class="pr-feedback-repo">{{ feedback.repo_full_name }} <span class="pr-number">#{{ feedback.pr_number }}</span></p>
        <h3>{{ feedback.title }}</h3>
        <p class="pr-feedback-meta"><span v-if="feedback.last_feedback_by">@{{ feedback.last_feedback_by }} · </span>{{ timeAgo(feedback.last_feedback_at) }}</p>
        <blockquote v-if="feedback.last_feedback_summary">{{ feedback.last_feedback_summary }}</blockquote>
        <div class="pr-dialog-actions">
          <button
            v-if="feedback.has_new_feedback"
            type="button"
            class="pr-action"
            :disabled="acknowledging.has(feedback.id)"
            @click="markRead(feedback)"
          >{{ acknowledging.has(feedback.id) ? '标记中…' : '标记已阅' }}</button>
          <a v-if="prHref(feedback.url)" :href="prHref(feedback.url)" target="_blank" rel="noopener noreferrer" class="pr-action pr-primary">
            去 GitHub 查看 <ArrowUpRight :size="14" aria-hidden="true" />
          </a>
        </div>
      </div>
    </ElDialog>
  </div>
</template>
