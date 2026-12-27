import type { AnswerReview, Citation, Conversation, ConversationMessage, KnowledgeChunk, KnowledgeDocument } from '../types/knowledge'
import type { ReviewCard, ReviewRecord } from '../types/reviews'
import { dayMs, seedId, timestamp } from './utils'

const sourceCatalog = [
  ['RAG 系统评估方法与实践.md', 'markdown', 131072, '第 3.2 节 > 检索质量', null, 'Recall@K 衡量前 K 个结果覆盖了多少相关文档。NDCG 对相关性和排序位置加权。'],
  ['2025 产品需求文档.pdf', 'pdf', 4404019, '第 4.1 节 > 验收标准', 21, '端到端验收同时观察任务完成率、用户满意度与无依据回答的比例。'],
  ['掘金 · 大模型应用周刊 RSS', 'rss', 0, '本期精选 > Agent 评估', null, '在离线评测和线上反馈间建立闭环，使用回归集跟踪工具调用成功率。'],
  ['向量检索优化笔记.md', 'markdown', 88064, '第 2.1 节 > 检索调优', null, '重排在召回候选集内工作。提高初步召回覆盖率，再用语义相关性优化候选的排序。'],
  ['用户研究访谈纪要 Q3.pdf', 'pdf', 2936013, '第 2 节 > 访谈发现', 5, '用户希望看到回答中的文档名称、段落标题和页码，以便回到原文核对。'],
  ['少数派 · 效率工具 RSS', 'rss', 0, '本期精选 > 知识整理', null, '用主题和来源组织技术笔记，保留可追溯的原文引用。'],
] as const

export const documents: KnowledgeDocument[] = sourceCatalog.map(([title, source_type, file_size_bytes], index) => ({
  id: seedId(200 + index),
  title,
  source_type,
  source_url: source_type === 'rss' ? (index === 2 ? 'https://juejin.cn/rss' : 'https://sspai.com/feed') : '',
  file_size_bytes,
  status: 'ready',
  chunk_count: 1,
  card_count: 2,
  error_msg: '',
  last_synced_at: timestamp(-dayMs),
  created_at: timestamp(-(index + 2) * dayMs),
  updated_at: timestamp(-dayMs),
}))

export const chunks: KnowledgeChunk[] = sourceCatalog.map(([, , , heading_path, page_no, content], index) => ({
  chunk_id: seedId(300 + index),
  doc_id: documents[index].id,
  doc_title: documents[index].title,
  heading_path,
  page_no,
  content,
  previous_context: '以下为该章节讨论的关键问题。',
  next_context: '结合该指标和样例验证数据，形成可重复的评估流程。',
}))

export function toCitation(chunk: KnowledgeChunk, index: number): Citation {
  return {
    num: index + 1,
    chunk_id: chunk.chunk_id,
    doc_id: chunk.doc_id,
    doc_title: chunk.doc_title,
    heading_path: chunk.heading_path,
    page_no: chunk.page_no,
    snippet: Array.from(chunk.content).slice(0, 180).join(''),
    score: Math.max(0.6, 0.91 - index * 0.04),
  }
}

export const conversations: Conversation[] = [{
  id: seedId(400),
  title: 'RAG 的评估指标',
  selected_doc_ids: [],
  created_at: timestamp(-dayMs),
  updated_at: timestamp(-dayMs),
}]

export const initialReview: AnswerReview = {
  score: 92,
  citation_total: 3,
  citation_verified: 3,
  consistency: 'pass',
  warnings: [{ claim: '可补充指标适用范围和离线评估集的定义。', severity: 'info' }],
  summary: '关键指标和引用原文一致，三处来源均可定位。',
}

export const messages: ConversationMessage[] = [
  {
    id: seedId(401), conversation_id: conversations[0].id, role: 'user',
    content: 'RAG 的评估指标主要有哪些？', citations: [], review_status: 'none', review_result: null,
    latency_ms: 0, is_saved_note: false, feedback: '', created_at: timestamp(-dayMs),
  },
  {
    id: seedId(402), conversation_id: conversations[0].id, role: 'assistant',
    content: [
      'RAG 的评估可以从三层来做：检索质量、生成质量和端到端效果。先核对召回结果是否覆盖相关文档 [1]，再观察重排和回答质量 [2]。',
      '### 主要指标',
      '| 维度 | 核心指标 | 衡量方式 |',
      '| --- | --- | --- |',
      '| 检索质量 | Recall@K、NDCG | 用相关片段标注衡量覆盖率与排序质量 [1] |',
      '| 生成质量 | 忠实度、相关性 | 用原文检查回答中的关键事实与引用 [2] |',
      '| 端到端 | 任务完成率、满意度 | 在标准问题集上记录任务完成和无依据回答比例 [3] |',
      '> 重排在召回候选集内工作。先提高初步召回覆盖率，再优化候选排序。 [2]',
    ].join('\n'),
    citations: [chunks[0], chunks[3], chunks[1]].map(toCitation), review_status: 'ready', review_result: initialReview,
    latency_ms: 1620, is_saved_note: false, feedback: '', created_at: timestamp(-dayMs + 1620),
  },
]

const cardQuestions = [
  ['Recall@K 与 NDCG 的核心区别是什么？分别适合衡量哪类检索质量？', '如何评估相关结果的覆盖率？'],
  ['端到端验收观察哪些指标？', '什么是无依据回答？'],
  ['为什么要同时做离线评测和线上回归？', '如何验证 Agent 工具调用是否稳定？'],
  ['重排在检索链路中起什么作用？', '初步召回的优化目标是什么？'],
  ['知识库引用需要保留哪些信息？', '如何让用户回到引用原文？'],
  ['如何按主题整理技术笔记？', '为什么要保留技术笔记的来源？'],
]

export const reviewCards: ReviewCard[] = chunks.flatMap((chunk, index) =>
  cardQuestions[index].map((question, offset) => ({
    id: seedId(500 + index * 2 + offset),
    doc_id: chunk.doc_id,
    chunk_id: chunk.chunk_id,
    heading_path: chunk.heading_path,
    question,
    answer: index === 0 && offset === 0
      ? chunk.content + ' 前者适合衡量召回能力，后者适合衡量排序效果。'
      : chunk.content,
    hint: '回想原文中列出的关键指标或步骤。',
    difficulty: offset ? 'easy' : 'medium',
    tags: ['知识库'],
    mastery_state: (['new', 'learning', 'fading', 'mastered'] as const)[(index + offset) % 4],
    interval_days: index < 3 ? 0 : 7,
    review_count: index < 3 ? 0 : 1,
    next_review_at: timestamp(index < 3 ? -dayMs : 2 * dayMs),
    last_reviewed_at: index < 3 ? null : timestamp(-dayMs),
  })),
)

export const reviewRecords: ReviewRecord[] = reviewCards.flatMap((card) => card.last_reviewed_at ? [{
  card_id: card.id,
  question: card.question,
  rating: 'remembered',
  interval_days: 7,
  reviewed_at: card.last_reviewed_at,
}] : [])
