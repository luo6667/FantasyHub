import type { PullRequest } from '../types/prs'
import { dayMs, seedId, timestamp } from './utils'

const sample = [
  ['langchain-ai/langgraph', 2847, 'feat: add human-in-the-loop interrupt API', 'open', 'passed', 'changes_requested', 'feature', true],
  ['ollama/ollama', 5123, 'fix: improve model pull resume on network error', 'open', 'passed', 'commented', 'bug', true],
  ['shadcn-ui/ui', 1892, 'docs: update theming guide for dark mode', 'open', 'failed', 'pending', 'docs', true],
  ['microsoft/markitdown', 347, 'perf: faster PDF parsing with PyMuPDF', 'merged', 'passed', 'approved', 'perf', false],
  ['browser-use/browser-use', 1187, 'feat: add vision grounding for element location', 'open', 'pending', 'pending', 'feature', false],
  ['microsoft/markitdown', 89, 'fix: support PPT to Markdown with table parsing', 'merged', 'passed', 'approved', 'bug', false],
  ['openai/openai-cookbook', 472, 'docs: add streaming example for reasoning models', 'open', 'passed', 'pending', 'docs', false],
] as const

export const prs: PullRequest[] = sample.map(([repo, pr_number, title, state, ci_status, review_state, label, needsFeedback], index) => ({
  id: seedId(600 + index),
  repo_full_name: repo,
  pr_number,
  title,
  url: `https://github.com/${repo}/pull/${pr_number}`,
  state,
  author: 'luo6667',
  base_branch: 'main',
  head_branch: `${label}/${title.split(': ')[1].split(' ').slice(0, 3).join('-')}`,
  ci_status,
  ci_passed_count: ci_status === 'passed' ? 12 : ci_status === 'failed' ? 10 : 7,
  ci_total_count: 12,
  has_new_feedback: needsFeedback,
  review_state,
  comment_count: 6 - index % 5,
  labels: [label],
  last_feedback_by: needsFeedback ? 'maintainer' : '',
  last_feedback_summary: needsFeedback ? '维护者更新了评审反馈。' : '',
  last_feedback_at: needsFeedback ? timestamp(-dayMs / 12 * (index + 1)) : null,
  github_updated_at: timestamp(-dayMs / 12 * (index + 1)),
  synced_at: timestamp(-dayMs / 12),
}))

// Mock event dates for each PR in sample order. Sync changes the fetch time, not these activity dates.
const openedDaysAgo = [0, 1, 3, 5, 2, 6, 0]
const mergedDaysAgo = [null, null, null, 1, null, 4, null]

export function prActivity() {
  return Array.from({ length: 7 }, (_, index) => {
    const daysAgo = 6 - index
    return {
      date: timestamp(-daysAgo * dayMs).slice(0, 10),
      opened: openedDaysAgo.filter((day) => day === daysAgo).length,
      merged: mergedDaysAgo.filter((day) => day === daysAgo).length,
    }
  })
}
