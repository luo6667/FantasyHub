import { BookOpen, Bookmark, BriefcaseBusiness, Lightbulb, Rocket, Wrench } from '@lucide/vue'
import type { Purpose } from '../../types/bookmarks'

export const purposeInfo = {
  learn: { label: '想学', description: '系统学习 · 教程与经典项目', icon: BookOpen },
  use: { label: '想用', description: '直接上手 · 可跑的工具与 Demo', icon: Rocket },
  reference: { label: '参考', description: '查询指南 · 架构与最佳实践', icon: Bookmark },
  interview: { label: '面试', description: '备战求职 · 题库与面经', icon: BriefcaseBusiness },
  inspire: { label: '灵感', description: '激发创意 · 产品与设计案例', icon: Lightbulb },
  tool: { label: '工具', description: '效率提升 · 日常高频使用', icon: Wrench },
} satisfies Record<Purpose, { label: string; description: string; icon: typeof Bookmark }>

const artwork = import.meta.glob<string>('../../assets/bookmarks/*.webp', {
  eager: true, query: '?url', import: 'default',
})

const projectMarks: Record<string, string> = {
  'github.com/langchain-ai/langgraph': 'langgraph',
  'datawhalechina.github.io/llm-universe': 'llm-universe',
  'github.com/karpathy/nanogpt': 'nanogpt',
  'github.com/ollama/ollama': 'ollama',
  'github.com/shadcn-ui/ui': 'shadcn',
  'github.com/browser-use/browser-use': 'browser-use',
  'github.com/donnemartin/system-design-primer': 'system-design',
  'github.com/microsoft/markitdown': 'markitdown',
  'go.dev/doc/effective_go': 'system-resources',
  'github.com/cyc2018/cs-notes': 'cs-notes',
  'github.com/yangshun/front-end-interview-handbook': 'frontend',
  'github.com/llmware-ai/llmware': 'llmware',
  'linear.app': 'linear',
  'vercel.com': 'vercel',
  'www.notion.so/product/ai': 'notion',
  'www.raycast.com': 'raycast',
  'obsidian.md': 'obsidian',
  'excalidraw.com': 'excalidraw',
}

export function asWebUrl(value: string) {
  try {
    const url = new URL(value)
    return url.protocol === 'https:' || url.protocol === 'http:' ? url : undefined
  } catch {
    return undefined
  }
}

export function bookmarkMark(url?: URL) {
  if (!url) return undefined
  const key = (url.hostname + url.pathname.replace(/\/+$/, '')).toLowerCase()
  const name = projectMarks[key]
  return name ? artwork[`../../assets/bookmarks/${name}.webp`] : undefined
}

export function errorMessage(error: unknown, fallback: string) {
  return error instanceof Error ? error.message : fallback
}
