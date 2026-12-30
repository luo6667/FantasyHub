import { BookOpen, Bookmark, Bot, BriefcaseBusiness, CalendarDays, Database, Folder, Lightbulb, PanelsTopLeft, Rocket, Server, Star, Wrench } from '@lucide/vue'

export const categoryIcons = {
  frontend: { label: '前端', component: PanelsTopLeft },
  backend: { label: '后端', component: Server },
  database: { label: '数据库', component: Database },
  robot: { label: 'AI Agent', component: Bot },
  calendar: { label: '日常使用', component: CalendarDays },
  star: { label: '好用的项目', component: Star },
  folder: { label: '其他', component: Folder },
  book: { label: '学习', component: BookOpen },
  rocket: { label: '上手', component: Rocket },
  bookmark: { label: '参考', component: Bookmark },
  briefcase: { label: '面试', component: BriefcaseBusiness },
  lightbulb: { label: '灵感', component: Lightbulb },
  wrench: { label: '工具', component: Wrench },
}

export function categoryIcon(icon: string) {
  return categoryIcons[icon as keyof typeof categoryIcons]?.component ?? Folder
}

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
