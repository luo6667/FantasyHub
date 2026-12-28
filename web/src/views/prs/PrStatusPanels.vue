<script setup lang="ts">
import { ArrowRight } from '@lucide/vue'
import { computed } from 'vue'
import { useChartColors } from '../../composables/useChartColors'
import type { PrOverview, PullRequest } from '../../types/prs'
import { activityChart, ciChart, ciStatuses, PrChart } from './chartOptions'
import { ciInfo, timeAgo } from './presentation'

const props = defineProps<{ overview: PrOverview }>()
defineEmits<{ showFeedback: [item: PullRequest]; allFeedback: []; failedCi: [] }>()

const colors = useChartColors()
const distribution = computed(() => props.overview.ci_distribution)
const total = computed(() => ciStatuses.reduce((sum, status) => sum + distribution.value[status], 0))
const completed = computed(() => distribution.value.passed + distribution.value.failed)
const pie = computed(() => ciChart(distribution.value, colors.value))
const pieLabel = computed(() => 'CI 状态分布，' + ciStatuses.map((status) => ciInfo[status].label + ' ' + distribution.value[status] + ' 项').join('，'))
const points = computed(() => [...props.overview.activity_trend].sort((left, right) => left.date.localeCompare(right.date)))
const trend = computed(() => activityChart(points.value, colors.value))
const opened = computed(() => points.value.reduce((sum, point) => sum + point.opened, 0))
const merged = computed(() => points.value.reduce((sum, point) => sum + point.merged, 0))
</script>

<template>
  <aside class="pr-status-panels" aria-label="CI、反馈与活动概览">
    <section class="pr-panel pr-ci-panel" aria-labelledby="pr-ci-title">
      <header class="pr-panel-heading">
        <div><h2 id="pr-ci-title">CI 状态概览</h2><p>按 PR 汇总检查状态</p></div>
        <button v-if="distribution.failed" type="button" class="pr-link" @click="$emit('failedCi')">
          看失败项 <ArrowRight :size="14" aria-hidden="true" />
        </button>
      </header>
      <div class="pr-ci-layout">
        <div class="pr-donut">
          <PrChart v-if="total" class="pr-donut-chart" :option="pie" :label="pieLabel" />
          <span v-else class="pr-donut-placeholder" aria-hidden="true"></span>
          <div class="pr-donut-center">
            <strong>{{ completed ? overview.ci_pass_rate + '%' : '—' }}</strong>
            <span>已完成通过率</span>
          </div>
        </div>

        <ul class="pr-ci-legend">
          <li v-for="status in ciStatuses.filter((value) => value !== 'unknown' || distribution[value] > 0)" :key="status" :style="{ '--status-color': colors[ciInfo[status].color] }">
            <span class="pr-legend-label"><span aria-hidden="true"></span>{{ ciInfo[status].label }}</span>
            <span class="pr-legend-track" aria-hidden="true">
              <span :style="{ width: (total ? 100 * distribution[status] / total : 0) + '%' }"></span>
            </span>
            <strong>{{ total ? Math.round(100 * distribution[status] / total) : 0 }}%</strong>
          </li>
        </ul>
      </div>
      <dl class="pr-ci-counts">
        <div><dt>已完成</dt><dd>{{ completed }} 个</dd></div>
        <div><dt>失败</dt><dd>{{ distribution.failed }} 个</dd></div>
        <div><dt>运行中</dt><dd>{{ distribution.pending }} 个</dd></div>
      </dl>
    </section>

    <section class="pr-panel pr-feedback-panel" aria-labelledby="pr-feedback-title">
      <header class="pr-panel-heading">
        <div><h2 id="pr-feedback-title">需要你的反馈</h2><p>维护者的新评论、评审与 CI 提醒</p></div>
        <span class="pr-feedback-count">{{ overview.counts.has_feedback }} 条待处理</span>
        <button v-if="overview.counts.has_feedback" type="button" class="pr-link" @click="$emit('allFeedback')">
          全部 <ArrowRight :size="14" aria-hidden="true" />
        </button>
      </header>

      <ul v-if="overview.feedback.length" class="pr-feedback-list">
        <li v-for="pr in overview.feedback.slice(0, 4)" :key="pr.id" :data-pr="pr.pr_number">
          <span class="pr-feedback-dot" :data-ci="pr.ci_status" aria-hidden="true"></span>
          <div>
            <p class="pr-feedback-repo">{{ pr.repo_full_name }} <span class="pr-number">#{{ pr.pr_number }}</span></p>
            <h3>{{ pr.title }}</h3>
            <p class="pr-feedback-meta"><span v-if="pr.last_feedback_by">@{{ pr.last_feedback_by }} · </span>{{ timeAgo(pr.last_feedback_at) }}</p>
          </div>
          <button type="button" class="pr-action" :aria-label="'查看反馈 #' + pr.pr_number" @click="$emit('showFeedback', pr)">查看反馈</button>
        </li>
      </ul>
      <p v-else class="pr-empty">暂时没有需要处理的反馈。</p>
    </section>

    <section class="pr-panel pr-trend-panel" aria-labelledby="pr-trend-title">
      <header class="pr-panel-heading">
        <div><h2 id="pr-trend-title">本周 PR 活动趋势</h2><p>近 7 天累计新增与合并</p></div>
      </header>
      <div v-if="points.length" class="pr-trend-chart">
        <PrChart :option="trend" :label="'PR 活动趋势，新增 ' + opened + ' 个，已合并 ' + merged + ' 个'" />
      </div>
      <p v-else class="pr-empty">暂无活动记录。</p>
      <div v-if="points.length" class="pr-trend-legend">
        <span><span aria-hidden="true"></span> 新增 {{ opened }}</span>
        <span><span aria-hidden="true"></span> 已合并 {{ merged }}</span>
      </div>
    </section>
  </aside>
</template>
