import type { ReportIssue, TrendingRepo } from '../../types/reports'

import browserUse from '../../assets/bookmarks/browser-use.webp'
import langgraph from '../../assets/bookmarks/langgraph.webp'
import markitdown from '../../assets/bookmarks/markitdown.webp'
import ollama from '../../assets/bookmarks/ollama.webp'
import shadcn from '../../assets/bookmarks/shadcn.webp'
import github from '../../assets/reports/github.webp'
import eino from '../../assets/reports/eino.webp'
import adk from '../../assets/reports/adk-go.webp'
import mcp from '../../assets/reports/mcp-go.webp'
import openai from '../../assets/reports/openai.webp'
import deepseek from '../../assets/reports/deepseek.webp'
import stanford from '../../assets/reports/stanford.webp'

const projectMarks = new Map([
  ['github.com/langchain-ai/langgraph', langgraph],
  ['github.com/ollama/ollama', ollama],
  ['github.com/shadcn-ui/ui', shadcn],
  ['github.com/microsoft/markitdown', markitdown],
  ['github.com/browser-use/browser-use', browserUse],
  ['github.com/cloudwego/eino', eino],
  ['github.com/google/adk-go', adk],
  ['github.com/mark3labs/mcp-go', mcp],
])

const newsImages = new Map([['OpenAI', openai], ['DeepSeek', deepseek], ['Stanford HAI', stanford]])

export { github as githubMark }

export function webHref(value: string) {
  try {
    const url = new URL(value)
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.href : undefined
  } catch {
    return undefined
  }
}

export function projectMark(value: string) {
  const href = webHref(value)
  if (!href) return undefined
  const url = new URL(href)
  const key = (url.hostname + url.pathname.replace(/\/+$/, '')).toLowerCase()
  return projectMarks.get(key)
}

export function newsImage(source: string) {
  return newsImages.get(source)
}

const largeNumber = new Intl.NumberFormat('en-US')
export function formatCount(value: number) {
  return largeNumber.format(value)
}

export function compactCount(value: number) {
  if (Math.abs(value) >= 1_000_000) return Number((value / 1_000_000).toFixed(1)) + 'm'
  if (Math.abs(value) >= 1_000) return Number((value / 1000).toFixed(1)) + 'k'
  return formatCount(value)
}

const fullDate = new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: 'numeric', day: 'numeric', timeZone: 'UTC' })
const shortDate = new Intl.DateTimeFormat('zh-CN', { month: 'numeric', day: 'numeric', timeZone: 'UTC' })

export function issueDates(issue: ReportIssue) {
  const start = new Date(issue.period_start)
  const end = new Date(issue.period_end)
  return fullDate.format(start) + ' — ' + (start.getUTCFullYear() === end.getUTCFullYear() ? shortDate : fullDate).format(end)
}

const badgeDate = new Intl.DateTimeFormat('zh-CN', { month: 'long', day: 'numeric', timeZone: 'UTC' })

export function formatPeriodDay(date: string) {
  return badgeDate.format(new Date(date))
}

export function isCurrentIssue(issue: ReportIssue) {
  const now = new Date()
  const today = [now.getFullYear(), now.getMonth() + 1, now.getDate()].map(n => String(n).padStart(2, '0')).join('-')
  return issue.period_start.slice(0, 10) <= today && today <= issue.period_end.slice(0, 10)
}

export function issueStatus(status: ReportIssue['status']) {
  return { generating: '生成中', ready: '已生成', failed: '生成失败' }[status]
}

export function isAiProject(repo: TrendingRepo) {
  return repo.tags.some((tag) => /\b(?:ai|ml|agent|rag)\b|本地模型|多模态|视觉/i.test(tag))
}

export function reportError(error: unknown, fallback: string) {
  return error instanceof Error ? error.message : fallback
}
