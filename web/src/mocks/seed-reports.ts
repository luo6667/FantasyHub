import type { WeeklyReport } from '../types/reports'
import { dayMs, isoWeek } from './utils'

export function makeReport(offset: number, issueNo: number): WeeklyReport {
  const trend = [14, 23, 20, 36, 35, 42, 50]
  const period = isoWeek(offset)
  const monday = Date.parse(period.period_start + 'T08:00:00Z')
  const published = (day: number) => new Date(Math.min(Date.now(), monday + day * dayMs)).toISOString()
  const report: WeeklyReport = {
    ...period,
    issue_no: issueNo,
    status: 'ready',
    ai_summary: '本周开源项目继续关注 Agent 编排、本地模型和文档处理。LangGraph 的人工审核流程获得关注，Ollama 与 MarkItDown 适合快速验证本地知识库方案。',
    metrics: {
      github_count: 5,
      new_stars: 30170,
      news_count: 3,
      pr_alerts: 3,
      week_over_week: { github_count: 25, new_stars: 31, news_count: 50, pr_alerts: 20 },
      sparklines: { github_count: trend, new_stars: [10, 18, 30, 28, 35, 43, 57], news_count: [4, 7, 5, 7, 9, 12, 15], pr_alerts: [9, 5, 13, 10, 17, 14, 21] },
    },
    trending_repos: [
      { name: 'langchain-ai / langgraph', url: 'https://github.com/langchain-ai/langgraph', lang: 'Python',
        stars: 98200, delta_stars: 8423, forks: 12400, desc: '构建有状态的多步骤 LLM 与 Agent 工作流。',
        ai_comment: '可以在工作流内暂停并等待人工审核，适合重复执行的任务。', tags: ['Agent'], sparkline: trend },
      { name: 'ollama / ollama', url: 'https://github.com/ollama/ollama', lang: 'Go',
        stars: 24700, delta_stars: 7105, forks: 2100, desc: '运行和管理本地大模型。',
        ai_comment: '本地工具调用和结构化输出降低了试用门槛。', tags: ['本地模型'], sparkline: [12, 18, 25, 31, 42, 44, 60] },
      { name: 'shadcn-ui / ui', url: 'https://github.com/shadcn-ui/ui', lang: 'TypeScript',
        stars: 78900, delta_stars: 5268, forks: 5600, desc: '可复制并定制的界面组件。',
        ai_comment: '用现成的无障碍原语加速界面迭代。', tags: ['UI 组件'], sparkline: [2, 12, 8, 25, 30, 24, 39] },
      { name: 'microsoft / markitdown', url: 'https://github.com/microsoft/markitdown', lang: 'Python',
        stars: 41300, delta_stars: 4976, forks: 3200, desc: '将办公文档转换成 Markdown。',
        ai_comment: '更统一的输入格式有助于下游分段与检索。', tags: ['RAG'], sparkline: [13, 21, 22, 23, 32, 39, 47] },
      { name: 'browser-use / browser-use', url: 'https://github.com/browser-use/browser-use', lang: 'Python',
        stars: 32600, delta_stars: 4398, forks: 3800, desc: '连接 Agent 与浏览器操作。',
        ai_comment: '可以用浏览器任务作为 Agent 的回归评估场景。', tags: ['Agent'], sparkline: [16, 19, 17, 29, 37, 35, 41] },
    ],
    ai_news: [
      { title: '实时多模态 API 的应用模式', url: 'https://platform.openai.com/docs/guides/realtime', source: 'OpenAI',
        summary: '语音与文本共享同一会话，应用可以处理低延迟交互。', published_at: published(4) },
      { title: 'DeepSeek API 模型与调用说明', url: 'https://api-docs.deepseek.com/', source: 'DeepSeek',
        summary: '用于评估不同调用模式的输出能力、成本与时延。', published_at: published(3) },
      { title: 'AI Index 报告', url: 'https://hai.stanford.edu/ai-index', source: 'Stanford HAI',
        summary: '从技术指标、产业投入和使用情况观察 AI 趋势。', published_at: published(2) },
    ],
    ai_opinions: [
      { title: '构建可评估的 Agent', url: 'https://blog.langchain.com/', source: 'LangChain Blog',
        summary: '先定义可观察的正确行为，再逐步扩大 Agent 的自主范围。', published_at: published(4) },
      { title: '让 Agent 从演示进入工作流', url: 'https://www.anthropic.com/research/building-effective-agents', source: 'Anthropic',
        summary: '简单的组合模式通常更容易调试和验证。', published_at: published(2) },
      { title: '开源模型落地需要哪些评估', url: 'https://ai.meta.com/research/', source: 'Meta AI',
        summary: '用与你的产品相关的任务评估模型，记录速度、资源占用与效果之间的取舍。', published_at: published(1) },
    ],
    keyword_trends: [
      { keyword: 'Agent', count: 9800 }, { keyword: '多模态', count: 7200 },
      { keyword: 'RAG', count: 5600 }, { keyword: '推理优化', count: 4800 },
      { keyword: '浏览器自动化', count: 3700 },
    ],
    recommendations: [
      { title: 'cloudwego / eino', url: 'https://github.com/cloudwego/eino', lang: 'Go', stars: 12400,
        desc: 'Go 语言 LLM 应用开发框架。', reason: '与你收藏的 LangGraph 和 Go 资料相关。', tags: ['AI Agent', 'Go'], is_bookmarked: false },
      { title: 'google / adk-go', url: 'https://github.com/google/adk-go', lang: 'Go', stars: 3800,
        desc: '面向 Go 的 Agent Development Kit。', reason: '适合比较 Go Agent 工具抽象。', tags: ['AI Agent', 'Go'], is_bookmarked: false },
      { title: 'mark3labs / mcp-go', url: 'https://github.com/mark3labs/mcp-go', lang: 'Go', stars: 5100,
        desc: 'Go 语言的 Model Context Protocol 实现。', reason: '与你关注的 Agent 工具链相关。', tags: ['MCP', 'Go'], is_bookmarked: false },
    ],
  }

  if (offset < 0) {
    const lastWeek = offset === -1
    report.ai_summary = lastWeek
      ? '本期项目集中在前端组件、文档解析和浏览器自动化。用 MarkItDown 统一知识库输入，再通过 Browser Use 验证 Agent 的典型浏览器任务。'
      : '本期主要跟踪本地推理和文档索引。Ollama 可用于本地模型试验，MarkItDown 适合把办公文档转为检索管线可用的输入。'
    report.trending_repos = lastWeek
      ? report.trending_repos.filter(({ lang }) => lang !== 'Go')
      : report.trending_repos.slice(1, 4)
    report.ai_news = report.ai_news.slice(lastWeek ? 1 : 2)
    report.ai_opinions = report.ai_opinions.slice(lastWeek ? 1 : 0, lastWeek ? 3 : 1)
    report.keyword_trends = report.keyword_trends.map(({ keyword, count }) =>
      ({ keyword, count: Math.round(count * (lastWeek ? 0.76 : 0.62)) }))
    report.metrics.github_count = report.trending_repos.length
    report.metrics.new_stars = report.trending_repos.reduce((sum, { delta_stars }) => sum + delta_stars, 0)
    report.metrics.news_count = report.ai_news.length
    report.metrics.pr_alerts = lastWeek ? 2 : 1
  }

  return report
}

export const reports: WeeklyReport[] = [makeReport(0, 42), makeReport(-1, 41), makeReport(-2, 40)]
