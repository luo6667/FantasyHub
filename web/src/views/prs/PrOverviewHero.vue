<script setup lang="ts">
import { CalendarDays, Check, Clock3, GitPullRequest, RefreshCw, ShieldCheck } from '@lucide/vue'
import { computed } from 'vue'
import type { PrOverview } from '../../types/prs'
import { timeAgo, weekPeriod } from './presentation'

const props = defineProps<{ overview?: PrOverview; syncing: boolean; syncedAt: string }>()
defineEmits<{ sync: []; check: [] }>()

const range = computed(() => props.overview ? weekPeriod(props.overview) : '')
const cards = computed(() => {
  const overview = props.overview
  if (!overview) return []
  const completed = overview.ci_distribution.passed + overview.ci_distribution.failed
  return [
    { title: '全部 PR', value: overview.total, note: overview.counts.pending_review + ' 个待评审', icon: GitPullRequest, tone: 'brown' },
    { title: '待你处理', value: overview.pending_count, note: overview.counts.has_feedback + ' 条需反馈', icon: Clock3, tone: 'orange' },
    { title: '已合并', value: overview.merged_count, note: overview.total ? '占全部 ' + Math.round(overview.merged_count / overview.total * 100) + '%' : '暂无合并记录', icon: Check, tone: 'green' },
    { title: 'CI 通过率', value: completed ? overview.ci_pass_rate + '%' : '—', note: overview.ci_distribution.passed + ' / ' + completed + ' 个 PR 通过', icon: ShieldCheck, tone: 'blue' },
  ]
})
</script>

<template>
  <header class="pr-hero" :class="{ 'pr-hero-solo': !cards.length }">
    <div class="pr-intro">
      <p class="pr-breadcrumb">首页 <span>/</span> PR 监控</p>
      <div class="pr-title-line">
        <h1 id="page-title">PR 监控</h1>
        <span v-if="range" class="pr-period"><CalendarDays :size="15" aria-hidden="true" />{{ range }}</span>
      </div>
      <p class="pr-intro-copy">查看最新 Pull Request、CI 状态和需要处理的反馈。</p>
      <div class="pr-sync-actions">
        <button type="button" class="pr-action pr-primary" :disabled="syncing" @click="$emit('sync')">
          <RefreshCw :size="15" aria-hidden="true" :class="{ 'pr-spin': syncing }" />
          {{ syncing ? '正在同步…' : '立即同步 PR' }}
        </button>
        <button v-if="syncing" type="button" class="pr-link" @click="$emit('check')">刷新进度</button>
        <span v-else-if="syncedAt" class="pr-last-sync">上次同步 {{ timeAgo(syncedAt) }}</span>
      </div>
    </div>
    <section v-if="cards.length" class="pr-kpis" aria-label="PR 概览">
      <article v-for="card in cards" :key="card.title" class="pr-panel pr-kpi" :data-tone="card.tone">
        <span class="pr-kpi-icon"><component :is="card.icon" :size="20" aria-hidden="true" /></span>
        <dl><dt>{{ card.title }}</dt><dd>{{ card.value }}</dd></dl>
        <p>{{ card.note }}</p>
      </article>
    </section>
  </header>
</template>
