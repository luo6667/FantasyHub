import { CircleAlert, CircleCheck, CircleX, Clock3, GitMerge, GitPullRequest, MinusCircle } from '@lucide/vue'
import langgraph from '../../assets/bookmarks/langgraph.webp'
import ollama from '../../assets/bookmarks/ollama.webp'
import shadcn from '../../assets/bookmarks/shadcn.webp'
import markitdown from '../../assets/bookmarks/markitdown.webp'
import browserUse from '../../assets/bookmarks/browser-use.webp'
import type { CiStatus, PrFilter, PrOverview, PullRequest } from '../../types/prs'

export const filterLabels: Record<PrFilter, string> = {
  all: '全部', pending_review: '待评审', has_feedback: '有反馈', ci_failed: 'CI 失败', merged: '已合并',
}

export const ciInfo = {
  passed: { label: '通过', icon: CircleCheck, color: 'success' },
  failed: { label: '失败', icon: CircleX, color: 'danger' },
  pending: { label: '运行中', icon: Clock3, color: 'warning' },
  unknown: { label: '无结果', icon: MinusCircle, color: 'muted' },
} as const satisfies Record<CiStatus, { label: string; icon: typeof CircleCheck; color: string }>

const marks = new Map([
  ['langchain-ai/langgraph', langgraph],
  ['ollama/ollama', ollama],
  ['shadcn-ui/ui', shadcn],
  ['microsoft/markitdown', markitdown],
  ['browser-use/browser-use', browserUse],
])

export function repoMark(repo: string) {
  return marks.get(repo.toLowerCase())
}

export function prHref(value: string) {
  try {
    const parsed = new URL(value)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:' ? parsed.href : undefined
  } catch {
    return undefined
  }
}

export function rowState(pr: PullRequest) {
  if (pr.state === 'merged') return { icon: GitMerge, label: '已合并', tone: 'merged' }
  if (pr.state === 'closed') return { icon: MinusCircle, label: '已关闭', tone: 'unknown' }
  if (pr.ci_status === 'failed') return { icon: CircleX, label: 'CI 失败', tone: 'failed' }
  if (pr.has_new_feedback) return { icon: CircleAlert, label: '有新反馈', tone: 'feedback' }
  return { icon: GitPullRequest, label: '进行中', tone: 'open' }
}

export function ciCheckText(pr: PullRequest) {
  if (pr.ci_status === 'unknown' || !pr.ci_total_count) return ''
  const checks = pr.ci_passed_count + ' / ' + pr.ci_total_count
  return checks + (pr.ci_status === 'passed' ? ' 检查' : ' 通过')
}

const fullDate = new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: 'numeric', day: 'numeric', timeZone: 'UTC' })
const shortDate = new Intl.DateTimeFormat('zh-CN', { month: 'numeric', day: 'numeric', timeZone: 'UTC' })
const axisDate = new Intl.DateTimeFormat('en-US', { month: 'numeric', day: 'numeric', timeZone: 'UTC' })

export function weekPeriod(overview: PrOverview) {
  const dates = overview.activity_trend.map(({ date }) => date).sort()
  if (!dates.length) return ''
  const first = new Date(dates[0])
  const last = new Date(dates[dates.length - 1])
  if (!Number.isFinite(first.valueOf()) || !Number.isFinite(last.valueOf())) return ''
  return fullDate.format(first) + ' — ' + (first.getUTCFullYear() === last.getUTCFullYear() ? shortDate : fullDate).format(last)
}

export function chartDate(value: string) {
  const day = new Date(value)
  return Number.isFinite(day.valueOf()) ? axisDate.format(day) : value
}

export function timeAgo(value: string | null) {
  if (!value) return '暂无记录'
  const date = new Date(value)
  if (!Number.isFinite(date.valueOf())) return '暂无记录'
  const mins = Math.max(0, Math.floor((Date.now() - date.valueOf()) / 60_000))
  if (mins < 1) return '刚刚'
  if (mins < 60) return mins + ' 分钟前'
  if (mins < 1440) return Math.floor(mins / 60) + ' 小时前'
  if (mins < 10_080) return Math.floor(mins / 1440) + ' 天前'
  return fullDate.format(date)
}

export function prError(error: unknown, fallback: string) {
  return error instanceof Error ? error.message : fallback
}
