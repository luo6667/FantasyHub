<script setup lang="ts">
import ListPager from '../../components/ListPager.vue'
import FilterStrip from '../../components/FilterStrip.vue'
import { vSegment } from '../../composables/segmentRail'
import { ArrowLeft, ArrowUpRight, ChevronDown, GitFork, MessageSquare, Search } from '@lucide/vue'
import { ElInput } from 'element-plus'
import 'element-plus/es/components/input/style/css'
import { computed } from 'vue'
import { prFilters } from '../../types/prs'
import type { PrFilter, PullRequest } from '../../types/prs'
import { ciCheckText, ciInfo, filterLabels, prHref, repoMark, rowState, timeAgo } from './presentation'

const props = defineProps<{
  rows: PullRequest[]
  pages: number
  filter: PrFilter
  focusedId: string
  counts?: Record<PrFilter, number>
  loading: boolean
  error: string
  acknowledging: ReadonlySet<string>
}>()
const page = defineModel<number>('page', { required: true })
const query = defineModel<string>('query', { required: true })
const order = defineModel<'newest' | 'oldest'>('order', { required: true })
defineEmits<{ filter: [value: PrFilter]; ack: [item: PullRequest]; refresh: [] }>()

const items = computed(() => props.rows.map((pr) => ({
  pr, state: rowState(pr), logo: repoMark(pr.repo_full_name), url: prHref(pr.url),
})))
</script>

<template>
  <section class="pr-panel pr-list" aria-label="Pull Request 列表" :aria-busy="loading">
    <header class="pr-list-heading">
      <FilterStrip>
      <div v-segment class="pr-filters" role="group" aria-label="PR 状态筛选">
        <button
          v-for="value in prFilters"
          :key="value"
          type="button"
          :aria-pressed="filter === value"
          :data-filter="value"
          @click="$emit('filter', value)"
        >
          {{ filterLabels[value] }}
          <span v-if="counts">{{ counts[value] }}</span>
        </button>
      </div>
      </FilterStrip>
      <div class="pr-list-tools">
        <ElInput
          v-model="query"
          placeholder="搜索仓库或 PR…"
          aria-label="搜索 PR"
          clearable
          class="pr-search"
        >
          <template #prefix><Search :size="16" aria-hidden="true" /></template>
        </ElInput>
        <label class="pr-order">
          <select v-model="order" class="pr-action" aria-label="PR 排序">
            <option value="newest">最近更新</option>
            <option value="oldest">最早更新</option>
          </select>
          <ChevronDown :size="14" aria-hidden="true" />
        </label>
      </div>
    </header>

    <p v-if="error" class="pr-inline-error" role="alert">
      <span>{{ error }}</span><button type="button" class="pr-action" @click="$emit('refresh')">重试</button>
    </p>
    <p v-if="loading && !rows.length" class="pr-empty loading-placeholder" role="status">正在加载 PR…</p>
    <div v-else-if="!rows.length && !error" class="pr-empty">
      <p>{{ query.trim() ? '没有符合搜索条件的 PR。' : filter === 'has_feedback' ? '没有待处理的反馈。' : '暂无符合条件的 PR。' }}</p>
      <button v-if="query.trim()" type="button" class="pr-link" @click="query = ''">清除搜索</button>
    </div>

    <ListPager v-model="page" :pages="pages" label="PR 列表分页" />
    <ul v-if="rows.length" class="pr-list-items">
      <li v-for="{ pr, state, logo, url } in items" :key="pr.id" class="pr-row" :data-pr="pr.pr_number" :data-result="pr.id === focusedId || undefined">
        <span class="pr-row-state" :data-tone="state.tone" :title="state.label" :aria-label="state.label" role="img">
          <component :is="state.icon" :size="18" aria-hidden="true" />
        </span>
        <span class="pr-repo-mark">
          <img v-if="logo" :src="logo" alt="" width="33" height="33" />
          <GitFork v-else :size="19" aria-hidden="true" />
        </span>
        <div class="pr-row-details">
          <div class="pr-repo-line">
            <span :title="pr.repo_full_name">{{ pr.repo_full_name.replace('/', ' / ') }}</span>
            <span class="pr-number">#{{ pr.pr_number }}</span>
          </div>
          <h3 :title="pr.title"><component :is="url ? 'a' : 'span'" :href="url" target="_blank" rel="noopener noreferrer">{{ pr.title }}</component></h3>
          <div class="pr-details-line">
            <span class="pr-avatar" aria-hidden="true">{{ pr.author.charAt(0).toUpperCase() }}</span>
            <span>@{{ pr.author }}</span>
            <span aria-hidden="true">·</span>
            <time :datetime="pr.github_updated_at">{{ timeAgo(pr.github_updated_at) }}</time>
            <span aria-hidden="true">·</span>
            <span class="pr-branches" :title="pr.base_branch + ' ← ' + pr.head_branch">
              <span>{{ pr.base_branch }}</span><ArrowLeft :size="13" aria-hidden="true" /><span>{{ pr.head_branch }}</span>
            </span>
          </div>
          <div class="pr-row-tags">
            <span v-for="label in pr.labels" :key="label" class="pr-label" :data-label="label">{{ label }}</span>
            <span v-if="pr.state === 'merged'" class="pr-label pr-merged">已合并至 {{ pr.base_branch }}</span>
            <span v-else-if="pr.review_state === 'pending'" class="pr-label pr-pending">待评审</span>
            <span v-if="pr.has_new_feedback" class="pr-unread">需要你反馈</span>
          </div>
        </div>
        <div class="pr-row-side">
          <div class="pr-row-metrics">
            <span class="pr-ci-chip" :data-ci="pr.ci_status">
              <component :is="ciInfo[pr.ci_status].icon" :size="14" aria-hidden="true" />
              <span>CI {{ ciInfo[pr.ci_status].label }}</span>
              <span v-if="pr.ci_status !== 'unknown' && pr.ci_total_count">{{ ciCheckText(pr) }}</span>
            </span>
            <span class="pr-comments" :aria-label="pr.comment_count + ' 条评论'">
              <MessageSquare :size="15" aria-hidden="true" />{{ pr.comment_count }}
            </span>
          </div>
          <div class="pr-row-actions">
            <button
              v-if="pr.has_new_feedback"
              type="button"
              class="pr-action"
              :disabled="acknowledging.has(pr.id)"
              :aria-label="'标记已阅 #' + pr.pr_number"
              @click="$emit('ack', pr)"
            >{{ acknowledging.has(pr.id) ? '标记中…' : '标记已阅' }}</button>
            <a v-if="url" :href="url" target="_blank" rel="noopener noreferrer" class="pr-action pr-primary">
              查看 PR <ArrowUpRight :size="13" aria-hidden="true" />
            </a>
          </div>
        </div>
      </li>
    </ul>
    <footer v-if="rows.length" class="pr-list-footer">当前显示 {{ rows.length }} 个 PR</footer>
  </section>
</template>
