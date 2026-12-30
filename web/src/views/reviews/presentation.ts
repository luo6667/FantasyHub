import { CircleCheck, Contrast, RotateCcw } from '@lucide/vue'
import type { DocStatus, SourceType, MasteryState, ReviewCard, ReviewCategory, ReviewFilter, ReviewRating, ReviewSource } from '../../types/reviews'

export const reviewCategories = [
  { id: 'frontend', label: '前端' },
  { id: 'backend', label: '后端' },
  { id: 'database', label: '数据库' },
  { id: 'ai_agent', label: 'AI Agent' },
  { id: 'engineering', label: '工程化' },
  { id: 'other', label: '其他' },
] as const satisfies ReadonlyArray<{ id: ReviewCategory; label: string }>

export function sourceCardCount(source: ReviewSource, filter: ReviewFilter) {
  switch (filter) {
    case 'due': return source.due_count
    case 'learning': return source.learning_count
    case 'mastered': return source.mastered_count
    case 'all': return source.card_count
  }
}

export const reviewFilters = ['all', 'due', 'learning', 'mastered'] as const
export const filterLabels: Record<ReviewFilter, string> = { all: '全部', due: '待复习', learning: '学习中', mastered: '已掌握' }

export const masteryStates = ['mastered', 'learning', 'fading', 'new'] as const
export const masteryInfo: Record<MasteryState, { label: string; color: 'success' | 'accent' | 'warning' | 'muted' }> = {
  mastered: { label: '已掌握', color: 'success' },
  learning: { label: '学习中', color: 'accent' },
  fading: { label: '即将遗忘', color: 'warning' },
  new: { label: '新卡片', color: 'muted' },
}

export const ratings = [
  { key: '1', value: 'forgot', label: '忘记', description: '1 天后重学', icon: RotateCcw },
  { key: '2', value: 'vague', label: '模糊记得', description: '3 天后复习', icon: Contrast },
  { key: '3', value: 'remembered', label: '记得', description: '7 天后复习', icon: CircleCheck },
] as const satisfies ReadonlyArray<{ key: string; value: ReviewRating; label: string; description: string; icon: typeof CircleCheck }>

export const ratingLabels: Record<ReviewRating, string> = { forgot: '忘记', vague: '模糊记得', remembered: '记得' }
export const difficultyLabels: Record<ReviewCard['difficulty'], string> = { easy: '简单', medium: '中等', hard: '困难' }

const sourceNames: Record<SourceType, string> = { markdown: 'Markdown', pdf: 'PDF', }
const sourceStatuses: Record<DocStatus, string> = { ready: '可复习', pending: '等待处理', parsing: '生成知识点中', failed: '生成失败' }

export function sourceStatus(source: ReviewSource) {
  return sourceStatuses[source.status]
}

export function sourceSummary(source: ReviewSource) {
  if (!source.file_size_bytes) return sourceNames[source.source_type]
  const size = source.file_size_bytes >= 1024 ** 2
    ? (source.file_size_bytes / 1024 ** 2).toFixed(1) + ' MB'
    : Math.max(1, Math.round(source.file_size_bytes / 1024)) + ' KB'
  return sourceNames[source.source_type] + ' · ' + size
}

const dateTime = new Intl.DateTimeFormat('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false })

export function displayTime(value: string) {
  const date = new Date(value)
  return Number.isFinite(date.valueOf()) ? dateTime.format(date) : '—'
}

export function shortTime(value: string) {
  const elapsed = Date.now() - Date.parse(value)
  if (elapsed < 60_000) return '刚刚'
  if (elapsed < 3_600_000) return Math.floor(elapsed / 60_000) + ' 分钟前'
  if (elapsed < 86_400_000) return Math.floor(elapsed / 3_600_000) + ' 小时前'
  return displayTime(value)
}

export function errorText(error: unknown, fallback: string) {
  return error instanceof Error ? error.message : fallback
}
