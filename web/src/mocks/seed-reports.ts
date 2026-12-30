import type { WeeklyReport } from '../types/reports'
import { isoWeek } from './utils'

export function makeReport(offset: number, issueNo: number): WeeklyReport {
  const trend = [14, 23, 20, 36, 35, 42, 50]
  const period = isoWeek(offset)
  const report: WeeklyReport = {
    ...period,
    issue_no: issueNo,
    status: 'ready',
    ai_summary: '本周开源项目继续关注 Agent 编排、本地模型和文档处理。LangGraph 的人工审核流程获得关注，Ollama 与 MarkItDown 适合快速验证本地知识库方案。',
    metrics: {
      github_count: 5,
      new_stars: 30170,
      week_over_week: { github_count: 25, new_stars: 31 },
      sparklines: { github_count: trend, new_stars: [10, 18, 30, 28, 35, 43, 57] },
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
    keyword_trends: [
      { keyword: 'Agent', count: 9800 }, { keyword: '多模态', count: 7200 },
      { keyword: 'RAG', count: 5600 }, { keyword: '推理优化', count: 4800 },
      { keyword: '浏览器自动化', count: 3700 },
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
    report.keyword_trends = report.keyword_trends.map(({ keyword, count }) =>
      ({ keyword, count: Math.round(count * (lastWeek ? 0.76 : 0.62)) }))
    report.metrics.github_count = report.trending_repos.length
    report.metrics.new_stars = report.trending_repos.reduce((sum, { delta_stars }) => sum + delta_stars, 0)
  }

  return report
}

export const reports: WeeklyReport[] = [makeReport(0, 42), makeReport(-1, 41), makeReport(-2, 40)]
