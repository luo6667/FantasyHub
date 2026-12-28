import type { AnswerReview, Citation, Conversation, ConversationMessage, KnowledgeCategory, KnowledgeChunk, KnowledgeDocument } from '../types/knowledge'
import type { ReviewCard, ReviewRecord } from '../types/reviews'
import { dayMs, seedId, timestamp } from './utils'

const sourceCatalog = [
  ['RAG 检索评测入门.md', 'markdown', 8192, '检索质量', null, 'Recall@K 衡量前 K 个结果覆盖了多少相关文档。NDCG 对相关性和排序位置加权。', ['ai_agent'], ['rag']],
  ['Agent 问答验收清单.pdf', 'pdf', 64922, '端到端验收', 3, '端到端验收同时观察任务完成率、用户满意度与无依据回答的比例。', ['ai_agent'], ['rag']],
  ['后端工程示例周刊', 'rss', 0, '本期精选 > 幂等请求', null, '重试写请求时可以复用同一个幂等键，由服务端返回已处理的结果。', ['backend'], []],
  ['pgvector 检索与重排.md', 'markdown', 5324, '检索调优', null, '重排在召回候选集内工作。先提高初步召回覆盖率，再用语义相关性优化候选排序。', ['database', 'ai_agent'], ['rag']],
  ['手写 Promise.all.md', 'markdown', 3072, '结果顺序与拒绝', null, '按输入索引保存兑现值，以保证结果顺序。任一输入被拒绝时拒绝外层 Promise。', ['frontend', 'handcoding'], ['typescript']],
  ['滑动窗口题解.md', 'markdown', 4096, '最长无重复子串', null, '右指针扩展窗口。遇到重复字符时移动左指针，直到恢复窗口内字符唯一的条件。', ['algorithms'], ['leetcode', 'codetop']],
  ['手写 LRU 缓存.md', 'markdown', 3584, '哈希表与双向链表', null, '哈希表定位节点，双向链表按访问顺序排列节点。容量满时移除最久未使用的节点。', ['algorithms', 'handcoding'], ['leetcode', 'codetop']],
] satisfies [string, KnowledgeDocument['source_type'], number, string, number | null, string, KnowledgeCategory[], string[]][]

export const documents: KnowledgeDocument[] = sourceCatalog.map(([title, source_type, file_size_bytes, , , , category_ids, tag_ids], index) => ({
  id: seedId(240 + index),
  title,
  source_type,
  source_url: source_type === 'rss' ? 'https://example.com/backend.xml' : '',
  tags: { category_ids, tag_ids },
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
  chunk_id: seedId(340 + index),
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
  id: seedId(440),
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
    id: seedId(441), conversation_id: conversations[0].id, role: 'user',
    content: 'RAG 的评估指标主要有哪些？', citations: [], review_status: 'none', review_result: null,
    latency_ms: 0, is_saved_note: false, feedback: '', created_at: timestamp(-dayMs),
  },
  {
    id: seedId(442), conversation_id: conversations[0].id, role: 'assistant',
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
  ['如何安全地重试写请求？', '服务端收到同一个幂等键时应该怎么处理？'],
  ['重排在检索链路中起什么作用？', '初步召回的优化目标是什么？'],
  ['如何保持 Promise.all 的结果顺序？', '某个输入被拒绝时会发生什么？'],
  ['滑动窗口什么时候收缩？', '窗口必须满足什么条件？'],
  ['LRU 缓存如何定位节点？', '缓存容量满了以后移除哪个节点？'],
]

export const reviewCards: ReviewCard[] = chunks.flatMap((chunk, index) =>
  cardQuestions[index].map((question, offset) => ({
    id: seedId(540 + index * 2 + offset),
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
