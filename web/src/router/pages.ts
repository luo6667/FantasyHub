import { Bookmark, GraduationCap, Sparkles } from '@lucide/vue'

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
    name: 'reports',
    path: '/reports',
    label: '热点周报',
    title: '本周热点报告',
    description: 'GitHub 开源趋势 × AI 前沿动态。',
    icon: Sparkles,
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
