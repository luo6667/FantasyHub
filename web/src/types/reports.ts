import type { Purpose } from './bookmarks'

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
  news_count: number
  pr_alerts: number
  week_over_week: Record<'github_count' | 'new_stars' | 'news_count' | 'pr_alerts', number>
  sparklines: Record<'github_count' | 'new_stars' | 'news_count' | 'pr_alerts', number[]>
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

export interface ReportArticle {
  title: string
  url: string
  source: string
  summary: string
  published_at: string
}

export interface SaveRecommendation {
  title: string
  url: string
  purpose: Purpose
  tags?: string[]
}

export interface Recommendation {
  title: string
  url: string
  reason: string
  tags: string[]
  is_bookmarked: boolean
  lang: string
  stars: number
  desc: string
}

export interface WeeklyReport extends ReportIssue {
  ai_summary: string
  project_languages?: string[]
  has_ai_projects?: boolean
  metrics: ReportMetrics
  trending_repos: TrendingRepo[]
  ai_news: ReportArticle[]
  ai_opinions: ReportArticle[]
  keyword_trends: { keyword: string; count: number }[]
  recommendations: Recommendation[]
}
