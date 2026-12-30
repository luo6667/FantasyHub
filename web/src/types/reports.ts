
export interface ReportIssue {
  issue_key: string
  issue_no: number
  period_start: string
  period_end: string
  status: 'generating' | 'ready' | 'failed'
}

export interface ReportMetrics {
  github_count: number
  new_stars: number
  week_over_week: Record<'github_count' | 'new_stars', number>
  sparklines: Record<'github_count' | 'new_stars', number[]>
}

export interface TrendingRepo {
  name: string
  url: string
  lang: string
  stars: number
  delta_stars: number
  forks: number
  desc: string
  ai_comment: string
  tags: string[]
  sparkline: number[]
}

export interface TrendingStreak {
  name: string
  url: string
  weeks: number
}

export interface WeeklyReport extends ReportIssue {
  ai_summary: string
  project_languages?: string[]
  has_ai_projects?: boolean
  metrics: ReportMetrics
  trending_repos: TrendingRepo[]
  keyword_trends: { keyword: string; count: number }[]
}
