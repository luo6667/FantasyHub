import type { TrendingStreak } from '../types/reports'
import { emitMockEvent } from './events'
import { queueJob } from './jobs'
import { makeReport, reports } from './seed-reports'
import { findItem, isoWeek } from './utils'

export function hasCurrentReport() {
  const { issue_key } = isoWeek()
  return reports.some((item) => item.issue_key === issue_key && item.status !== 'failed')
}

export function enqueueReport() {
  const { issue_key } = isoWeek()
  const current = reports.find((item) => item.issue_key === issue_key)
  const next = makeReport(0, current?.issue_no ?? (reports[0]?.issue_no ?? 0) + 1)
  return queueJob(`report:${issue_key}`, 1250, () => {
    const index = reports.findIndex((item) => item.issue_key === issue_key)
    reports.splice(index, 1, next)
    emitMockEvent('report.ready', { issue_key, status: 'ready' })
  }, () => {
    if (current) current.status = 'generating'
    else reports.unshift({ ...next, status: 'generating' })
  })
}

export const reportHandlers = {
  listReports() {
    return reports.map(({ issue_key, issue_no, period_start, period_end, status }) =>
      ({ issue_key, issue_no, period_start, period_end, status }))
  },
  latestReport() {
    return findItem(reports, () => true, '周报')
  },
  getReport(issueKey: string) {
    return findItem(reports, (item) => item.issue_key === issueKey, '周报')
  },
  reportStreaks(issueKey: string): TrendingStreak[] {
    const report = findItem(reports, (item) => item.issue_key === issueKey, '周报')
    if (report.status !== 'ready') return []
    const readyWeeks = new Map(reports.filter((item) => item.status === 'ready').map((item) => [Date.parse(item.period_start), item]))
    const start = Date.parse(report.period_start)
    const week = 7 * 86_400_000
    return report.trending_repos.map(({ name, url }) => {
      let weeks = 1
      while (readyWeeks.get(start - weeks * week)?.trending_repos.some((project) => project.url === url)) weeks++
      return { name, url, weeks }
    }).filter(({ weeks }) => weeks >= 2).sort((first, second) => second.weeks - first.weeks).slice(0, 5)
  },
  generateReport() {
    enqueueReport()
    return { status: 'queued' } as const
  },

}
