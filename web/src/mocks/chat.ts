import { ApiError } from '../api/errors'
import type { ChatEvent } from '../types/events'
import type { AnswerReview, ChatRequest, ConversationMessage } from '../types/knowledge'
import { emitMockEvent } from './events'
import { queueJob } from './jobs'
import { conversationById } from './knowledge'
import { chunks, documents, messages, toCitation } from './seed-knowledge'
import { invalid, mockId, pause, timestamp } from './utils'

async function* createEvents(input: ChatRequest, signal: AbortSignal): AsyncGenerator<ChatEvent> {
  const started = performance.now()
  try {
    const conversation = conversationById(input.conversation_id)
    const question = input.question.trim()
    if (!question) invalid('问题不能为空')
    const selected = new Set(input.selected_doc_ids)
    const readyIds = new Set(documents.filter((doc) => doc.status === 'ready').map((doc) => doc.id))
    const keywords = question.toLowerCase().match(/[a-z0-9@]+|检索|评估|指标|重排|引用|验收|向量/g) ?? []
    const sources = chunks.filter((chunk) => readyIds.has(chunk.doc_id) && (!selected.size || selected.has(chunk.doc_id)))
      .map((chunk) => {
        const text = [chunk.doc_title, chunk.heading_path, chunk.content].join(' ').toLowerCase()
        return { chunk, relevance: keywords.filter((keyword) => text.includes(keyword)).length }
      })
      .sort((a, b) => b.relevance - a.relevance)
      .slice(0, 3)
    const citations = sources.map(({ chunk }, index) => toCitation(chunk, index))
    const content = citations.length
      ? `根据知识库资料，可以从以下角度看：\n\n${citations.map((entry) => `${entry.num}. ${entry.snippet} [${entry.num}]`).join('\n')}`
      : '当前选择的文档中没有可用的索引片段，无法给出有据可查的回答。'
    const messageId = mockId()
    const userMessage: ConversationMessage = {
      id: mockId(), conversation_id: conversation.id, role: 'user', content: question,
      citations: [], review_status: 'none', review_result: null, latency_ms: 0,
      is_saved_note: false, feedback: '', created_at: timestamp(),
    }

    await pause(150, signal)
    yield { type: 'citations', data: { message_id: messageId, citations } }
    await pause(110, signal)
    for (const text of Array.from(content)) {
      await pause(12, signal)
      yield { type: 'delta', data: { text } }
    }

    signal.throwIfAborted()
    const latency_ms = Math.round(performance.now() - started)
    const answer: ConversationMessage = {
      id: messageId, conversation_id: conversation.id, role: 'assistant', content, citations,
      review_status: 'pending', review_result: null, latency_ms,
      is_saved_note: false, feedback: '', created_at: timestamp(),
    }
    messages.push(userMessage, answer)
    conversation.updated_at = answer.created_at
    conversation.selected_doc_ids = [...selected]
    if (conversation.title === '新对话') conversation.title = Array.from(question).slice(0, 24).join('')

    queueJob(`answer-review:${messageId}`, 850, () => {
      const citation_verified = citations.filter(({ chunk_id }) => chunks.some((chunk) => chunk.chunk_id === chunk_id)).length
      const verified = citations.length > 0 && citation_verified === citations.length
      const warning = citations.length ? '部分引用的原文已不可用，请重新核对。' : '本次检索未找到可定位的引用。'
      const review_result: AnswerReview = {
        score: verified ? 92 : 70,
        citation_total: citations.length,
        citation_verified,
        consistency: verified ? 'pass' : 'warning',
        warnings: verified ? [] : [{ claim: warning, severity: 'info' }],
        summary: verified ? '回答中的引用均可定位到对应的知识库切片。' : warning,
      }
      answer.review_status = 'ready'
      answer.review_result = review_result
      emitMockEvent('kb.review.ready', {
        conversation_id: conversation.id, message_id: messageId, review_result,
      })
    })

    yield { type: 'done', data: { message_id: messageId, latency_ms, review_status: 'pending' } }
  } catch (error) {
    if (error instanceof ApiError && error.code !== null) {
      yield { type: 'error', data: { code: error.code, msg: error.message } }
      return
    }
    throw error
  }
}

export function mockChatStream(input: ChatRequest, signal?: AbortSignal): ReadableStream<Uint8Array> {
  const controller = new AbortController()
  const streamSignal = signal ? AbortSignal.any([controller.signal, signal]) : controller.signal
  const iterator = createEvents(input, streamSignal)
  const encoder = new TextEncoder()

  return new ReadableStream({
    async pull(stream) {
      const { value, done } = await iterator.next()
      if (done) stream.close()
      else stream.enqueue(encoder.encode(`event: ${value.type}\ndata: ${JSON.stringify(value.data)}\n\n`))
    },
    async cancel() {
      controller.abort()
      await iterator.return(undefined)
    },
  })
}
