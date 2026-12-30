import type { Bookmark, Purpose } from '../types/bookmarks'
import { dayMs, seedId, timestamp } from './utils'

const catalog = [
  ['learn', 'langchain-ai / langgraph', 'https://github.com/langchain-ai/langgraph', 'Python', '98.2k', ['Agent', '编排']],
  ['learn', '动手学大模型 · 基础教程', 'https://datawhalechina.github.io/llm-universe/', '教程', '', ['大模型', '教程']],
  ['learn', 'Andrej Karpathy · nanoGPT', 'https://github.com/karpathy/nanoGPT', 'Python', '42.1k', ['训练', '复现']],
  ['use', 'ollama / ollama', 'https://github.com/ollama/ollama', 'Go', '24.7k', ['本地模型', '推理']],
  ['use', 'shadcn-ui / ui', 'https://github.com/shadcn-ui/ui', 'TypeScript', '78.9k', ['UI 组件', 'React']],
  ['use', 'browser-use / browser-use', 'https://github.com/browser-use/browser-use', 'Python', '32.6k', ['Agent', '自动化']],
  ['reference', 'System Design Primer', 'https://github.com/donnemartin/system-design-primer', '文档', '28.4k', ['架构', '高可用']],
  ['reference', 'microsoft / markitdown', 'https://github.com/microsoft/markitdown', 'Python', '41.3k', ['文档处理', 'RAG']],
  ['reference', 'Go 语言实战指南', 'https://go.dev/doc/effective_go', 'Go', '', ['指南', '并发']],
  ['interview', 'CS-Notes 面试八股文', 'https://github.com/CyC2018/CS-Notes', '笔记', '', ['高频题', '系统']],
  ['interview', '前端面试题库', 'https://github.com/yangshun/front-end-interview-handbook', 'JavaScript', '', ['工程化', '题库']],
  ['interview', 'LLM 应用工程师面试题', 'https://github.com/llmware-ai/llmware', '面经', '', ['RAG', '评估']],
  ['inspire', 'Linear 产品设计', 'https://linear.app/', '案例', '', ['产品设计', 'SaaS']],
  ['inspire', 'Vercel 官网视觉', 'https://vercel.com/', '设计', '', ['网页', '排版']],
  ['inspire', 'Notion AI 交互', 'https://www.notion.so/product/ai', '交互', '', ['AI 交互', '写作']],
  ['tool', 'Raycast 效率启动器', 'https://www.raycast.com/', 'macOS', '', ['效率', '启动器']],
  ['tool', 'Obsidian 知识库', 'https://obsidian.md/', '笔记', '', ['双链', 'Markdown']],
  ['tool', 'Excalidraw 手绘白板', 'https://excalidraw.com/', '在线工具', '', ['白板', '协作']],
] as const satisfies ReadonlyArray<readonly [Purpose, string, string, string, string, readonly string[]]>

export const bookmarks: Bookmark[] = catalog.map(([purpose, title, url, lang, stars, tags], index) => ({
  id: seedId(100 + index),
  url,
  title,
  domain: new URL(url).hostname,
  purpose,
  ai_suggested_purpose: purpose,
  scrape_status: 'success',
  enrich_status: 'ready',
  tags: [...tags],
  badges: [{ lang, ...(stars ? { stars } : {}) }],
  source: 'web',
  error_msg: '',
  created_at: timestamp(-index * dayMs / 2),
  updated_at: timestamp(-index * dayMs / 2),
}))
