import { BookOpen, Bookmark, GitPullRequest, GraduationCap, Sparkles } from '@lucide/vue'

export const pages = [
  {
    name: 'bookmarks',
    path: '/bookmarks',
    label: '收藏',
    title: '我的收藏夹',
    description: '按用途整理你收藏的项目、资讯与工具。',
    icon: Bookmark,
  },
  {
    name: 'knowledge',
    path: '/knowledge',
    label: '知识库',
    title: '知识库',
    description: '导入文档，向你的知识库提问并追溯引用来源。',
    icon: BookOpen,
  },
  {
    name: 'reports',
    path: '/reports',
    label: '热点周报',
    title: '本周热点报告',
    description: 'GitHub 开源趋势 × AI 前沿动态 × PR 监控。',
    icon: Sparkles,
  },
  {
    name: 'prs',
    path: '/prs',
    label: 'PR监控',
    title: 'PR 监控',
    description: '查看 PR 最新动态、CI 状态与待处理反馈。',
    icon: GitPullRequest,
  },
  {
    name: 'reviews',
    path: '/reviews',
    label: '复习',
    title: '复习卡片',
    description: '基于遗忘曲线安排下次复习。',
    icon: GraduationCap,
  },
] as const
