import type {
  Conversation, ConversationMessage, CreateConversation, DocumentQuery, DocumentTags, DocumentUpload, KnowledgeChunk,
  KnowledgeDocument, RssFeed, RssInput, SourceType,
} from '../types/knowledge'
import type { RestInput } from '../types/rest'
import { emitMockEvent } from './events'
import { queueJob } from './jobs'
import { validateDocumentTags } from './knowledge-tags'
import { chunks, conversations, documents, messages, reviewCards, reviewRecords } from './seed-knowledge'
import { saveMockShare } from './shares'
import { findItem, invalid, matches, mockId, timestamp, webUrl } from './utils'

const feeds: RssFeed[] = documents.filter(doc => doc.source_type === 'rss').map(doc => ({
  id: doc.id, feed_url: doc.source_url, title: doc.title, status: 'active',
  item_count: doc.chunk_count, last_fetched_at: doc.last_synced_at,
}))
const shares = new Map<string, string>()

export const conversationById = (id: string) => findItem(conversations, (item) => item.id === id, '会话')
const documentById = (id: string) => findItem(documents, (item) => item.id === id, '文档')

function assistantMessage(id: string) {
  return findItem(messages, (message) => message.id === id && message.role === 'assistant', 'AI 回答')
}

function pushDocStatus(document: KnowledgeDocument) {
  emitMockEvent('kb.doc.status', {
    doc_id: document.id, status: document.status, chunk_count: document.chunk_count,
  })
}

function indexDocument(document: KnowledgeDocument, file?: File) {
  const text = file && document.source_type === 'markdown'
    ? file.text().catch(() => '')
    : Promise.resolve('')

  queueJob(`doc:${document.id}`, 1000, async () => {
    const content = await text
    if (!documents.includes(document)) return
    if (!chunks.some((item) => item.doc_id === document.id)) {
      const chunk: KnowledgeChunk = {
        chunk_id: mockId(), doc_id: document.id, doc_title: document.title,
        heading_path: '正文', page_no: document.source_type === 'pdf' ? 1 : null,
        content: content.trim() || `《${document.title}》的模拟索引正文。`,
        previous_context: '', next_context: '',
      }
      chunks.push(chunk)
      reviewCards.push({
        id: mockId(), doc_id: document.id, chunk_id: chunk.chunk_id, heading_path: chunk.heading_path,
        question: `《${document.title}》的正文介绍了什么？`,
        answer: Array.from(chunk.content).slice(0, 260).join(''), hint: '回顾原文开头。',
        difficulty: 'medium', tags: [], mastery_state: 'new', interval_days: 0,
        review_count: 0, next_review_at: timestamp(), last_reviewed_at: null,
      })
    }
    document.status = 'ready'
    document.chunk_count = chunks.filter((item) => item.doc_id === document.id).length
    document.card_count = reviewCards.filter((card) => card.doc_id === document.id).length
    document.last_synced_at = document.updated_at = timestamp()
    pushDocStatus(document)
  }, () => {
    document.status = 'parsing'
    document.error_msg = ''
    pushDocStatus(document)
    setTimeout(() => {
      if (!documents.includes(document) || document.status !== 'parsing') return
      document.status = 'embedding'
      pushDocStatus(document)
    }, 450)
  })
}

function newDocument(title: string, source_type: SourceType, tags: DocumentTags, source_url = '', file_size_bytes = 0): KnowledgeDocument {
  const document: KnowledgeDocument = {
    id: mockId(), title, source_type, source_url, file_size_bytes, tags,
    status: 'pending', chunk_count: 0, card_count: 0, error_msg: '', last_synced_at: null,
    created_at: timestamp(), updated_at: timestamp(),
  }
  documents.unshift(document)
  return document
}

function removeMatching<T>(records: T[], matches: (item: T) => boolean) {
  for (let index = records.length - 1; index >= 0; index -= 1) {
    if (matches(records[index])) records.splice(index, 1)
  }
}

export const knowledgeHandlers = {
  listDocuments(query?: DocumentQuery | void) {
    const { source_type, q, status } = query ?? {}
    return documents.filter((document) => (!source_type || document.source_type === source_type) &&
      (!status || document.status === status) && matches(q, document.title, document.source_url))
  },
  uploadDocument(input: DocumentUpload) {
    const file = input instanceof File ? input : input.file
    if (!/\.(md|markdown|pdf)$/i.test(file.name) || file.size === 0) invalid('请选择非空的 Markdown 或 PDF 文件')
    const tags = validateDocumentTags(input instanceof File ? undefined : input.tags)
    const document = newDocument(file.name, /\.pdf$/i.test(file.name) ? 'pdf' : 'markdown', tags, '', file.size)
    const accepted = structuredClone(document)
    indexDocument(document, file)
    return accepted
  },
  addWeb(input: RestInput<'addWeb'>) {
    const url = webUrl(input.url)
    const document = newDocument(input.title?.trim() || url.hostname, 'web', validateDocumentTags(input.tags), url.href)
    indexDocument(document)
    return document
  },
  addRss(input: RssInput) {
    const parsed = webUrl(input.feed_url)
    const tags = validateDocumentTags(input.tags)
    const existing = feeds.find((feed) => feed.feed_url === parsed.href)
    if (existing) return existing

    const feed: RssFeed = {
      id: mockId(), feed_url: parsed.href, title: input.title?.trim() || parsed.hostname,
      status: 'active', item_count: 0, last_fetched_at: null,
    }
    feeds.push(feed)
    const document = newDocument(feed.title, 'rss', tags, feed.feed_url)
    indexDocument(document)
    setTimeout(() => {
      if (documents.includes(document)) {
        feed.item_count = 1
        feed.last_fetched_at = timestamp()
      }
    }, 1100)
    return feed
  },
  deleteDocument(id: string) {
    const document = documentById(id)
    const cardIds = new Set(reviewCards.filter((card) => card.doc_id === id).map((card) => card.id))
    documents.splice(documents.indexOf(document), 1)
    if (document.source_type === 'rss') removeMatching(feeds, feed => feed.feed_url === document.source_url)
    removeMatching(chunks, (chunk) => chunk.doc_id === id)
    removeMatching(reviewCards, (card) => card.doc_id === id)
    removeMatching(reviewRecords, (record) => cardIds.has(record.card_id))
    for (const conversation of conversations) {
      conversation.selected_doc_ids = conversation.selected_doc_ids.filter((docId) => docId !== id)
    }
    return null
  },
  reindexDocument(id: string) {
    indexDocument(documentById(id))
    return { status: 'queued' } as const
  },
  getChunk(id: string) {
    return findItem(chunks, (chunk) => chunk.chunk_id === id, '原文切片')
  },
  listConversations() {
    return [...conversations].sort((a, b) => b.updated_at.localeCompare(a.updated_at))
  },
  createConversation(input?: CreateConversation | void) {
    const selected_doc_ids = [...new Set(input?.selected_doc_ids ?? [])]
    selected_doc_ids.forEach(documentById)
    const conversation: Conversation = {
      id: mockId(), title: input?.title?.trim() || '新对话', selected_doc_ids,
      created_at: timestamp(), updated_at: timestamp(),
    }
    conversations.unshift(conversation)
    return conversation
  },
  listMessages(id: string) {
    conversationById(id)
    return messages.filter((message) => message.conversation_id === id)
  },
  shareConversation(id: string) {
    const conversation = conversationById(id)
    const share_token = shares.get(id) ?? mockId()
    saveMockShare(share_token, conversation.title, messages.filter((message) => message.conversation_id === id))
    shares.set(id, share_token)
    return { share_token, url: new URL(`/knowledge?share=${share_token}`, globalThis.location.origin).href }
  },
  saveNote(id: string) {
    const message = assistantMessage(id)
    message.is_saved_note = true
    return message
  },
  setFeedback({ id, body }: RestInput<'setFeedback'>) {
    if (!['', 'up', 'down'].includes(body.feedback)) invalid('回答反馈无效')
    const message = assistantMessage(id)
    message.feedback = body.feedback
    return message
  },
  reviewAction({ id, body }: RestInput<'reviewAction'>): ConversationMessage {
    const message = assistantMessage(id)
    if (body.action !== 'approve' && body.action !== 'needs_edit') invalid('评审操作无效')
    if (!message.review_result) invalid('评审结果尚未就绪')
    message.review_status = body.action === 'approve' ? 'approved' : 'needs_edit'
    return message
  },
  knowledgeStats() {
    const active = knowledgeHandlers.listConversations()[0]
    const sessionMessages = messages.filter((message) => message.conversation_id === active?.id)
    const answers = sessionMessages.filter((message) => message.role === 'assistant')
    return {
      question_count: sessionMessages.length - answers.length,
      cited_doc_count: new Set(answers.flatMap((answer) => answer.citations.map(({ doc_id }) => doc_id))).size,
      avg_latency_ms: answers.length ? Math.round(answers.reduce((sum, answer) => sum + answer.latency_ms, 0) / answers.length) : 0,
      related_keywords: ['RAG', '评估指标', '向量检索', 'LLM-as-a-Judge'],
      related_documents: documents.filter(({ status }) => status === 'ready').slice(0, 3)
        .map(({ id, title, source_type }) => ({ id, title, source_type })),
    }
  },
}
