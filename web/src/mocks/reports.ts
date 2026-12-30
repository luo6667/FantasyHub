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
  generateReport() {
    enqueueReport()
    return { status: 'queued' } as const
  },

}
