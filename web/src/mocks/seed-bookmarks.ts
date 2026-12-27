import type { Bookmark, Purpose } from '../types/bookmarks'
import { dayMs, seedId, timestamp } from './utils'

const catalog = [
  ['learn', 'langchain-ai / langgraph', 'https://github.com/langchain-ai/langgraph', '构建有状态的多步骤 LLM 工作流，适合学习 Agent 编排。', 'Python', '98.2k', ['Agent', '编排']],
  ['learn', '动手学大模型 · 基础教程', 'https://datawhalechina.github.io/llm-universe/', '从 Token 到注意力机制，理解模型基础和应用实践。', '教程', '', ['大模型', '教程']],
  ['learn', 'Andrej Karpathy · nanoGPT', 'https://github.com/karpathy/nanoGPT', '从零复现小型 GPT，跟读短小的训练与采样代码。', 'Python', '42.1k', ['训练', '复现']],
  ['use', 'ollama / ollama', 'https://github.com/ollama/ollama', '在本地运行模型，一行命令完成下载和推理。', 'Go', '24.7k', ['本地模型', '推理']],
  ['use', 'shadcn-ui / ui', 'https://github.com/shadcn-ui/ui', '基于 Radix 和 Tailwind CSS 的可复用界面组件。', 'TypeScript', '78.9k', ['UI 组件', 'React']],
  ['use', 'browser-use / browser-use', 'https://github.com/browser-use/browser-use', '让 LLM 通过浏览器执行搜索和表单操作。', 'Python', '32.6k', ['Agent', '自动化']],
  ['reference', 'System Design Primer', 'https://github.com/donnemartin/system-design-primer', '查阅系统设计原理，比较缓存、分片和一致性策略。', '文档', '28.4k', ['架构', '高可用']],
  ['reference', 'microsoft / markitdown', 'https://github.com/microsoft/markitdown', '将 PDF、Word、Excel 等内容转成 Markdown。', 'Python', '41.3k', ['文档处理', 'RAG']],
  ['reference', 'Go 语言实战指南', 'https://go.dev/doc/effective_go', '查阅 Go 的接口、并发和错误处理惯用法。', 'Go', '', ['指南', '并发']],
  ['interview', 'CS-Notes 面试八股文', 'https://github.com/CyC2018/CS-Notes', '整理计算机网络、操作系统与常见数据库面试题。', '笔记', '', ['高频题', '系统']],
  ['interview', '前端面试题库', 'https://github.com/yangshun/front-end-interview-handbook', '覆盖 JavaScript、浏览器 API 与前端系统设计。', 'JavaScript', '', ['工程化', '题库']],
  ['interview', 'LLM 应用工程师面试题', 'https://github.com/llmware-ai/llmware', '结合真实工程场景复习 RAG、Agent 和评估。', '面经', '', ['RAG', '评估']],
  ['inspire', 'Linear 产品设计', 'https://linear.app/', '观察高信息密度下的任务层级和动效。', '案例', '', ['产品设计', 'SaaS']],
  ['inspire', 'Vercel 官网视觉', 'https://vercel.com/', '研究网格排版与首屏信息组织。', '设计', '', ['网页', '排版']],
  ['inspire', 'Notion AI 交互', 'https://www.notion.so/product/ai', '观察写作场景的引用浮层和 AI 操作入口。', '交互', '', ['AI 交互', '写作']],
  ['tool', 'Raycast 效率启动器', 'https://www.raycast.com/', '通过快捷键与扩展完成应用启动、窗口管理。', 'macOS', '', ['效率', '启动器']],
  ['tool', 'Obsidian 知识库', 'https://obsidian.md/', '以本地 Markdown 和双链组织个人笔记。', '笔记', '', ['双链', 'Markdown']],
  ['tool', 'Excalidraw 手绘白板', 'https://excalidraw.com/', '快速画架构图和流程图，支持协作。', '在线工具', '', ['白板', '协作']],
] as const satisfies ReadonlyArray<readonly [Purpose, string, string, string, string, string, readonly string[]]>

export const bookmarks: Bookmark[] = catalog.map(([purpose, title, url, summary, lang, stars, tags], index) => ({
  id: seedId(100 + index),
  url,
  title,
  domain: new URL(url).hostname,
  purpose,
  ai_suggested_purpose: purpose,
  summary,
  scrape_status: 'success',
  enrich_status: 'ready',
  tags: [...tags],
  badges: [{ lang, ...(stars ? { stars } : {}) }],
  source: 'web',
  error_msg: '',
  created_at: timestamp(-index * dayMs / 2),
  updated_at: timestamp(-index * dayMs / 2),
}))

export const groupSummaries: Record<Purpose, string> = {
  learn: '从模型基础进入 Agent 编排，先熟悉 LangGraph 的状态与节点。',
  use: '本地模型、组件和浏览器工具可以直接试用。',
  reference: '从系统设计和文档解析条目中查找工程实践。',
  interview: '按系统、前端和 LLM 应用三个方向梳理高频题。',
  inspire: '关注高信息密度布局、AI 写作和操作反馈的细节。',
  tool: '将常用启动器、笔记工具和协作白板放在一起。',
}
