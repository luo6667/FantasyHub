import { computed, onUnmounted, ref, shallowRef } from 'vue'
import { ApiError, request, streamChat } from '../../api'
import type { RealtimeEvents } from '../../types/events'
import type { Conversation, ConversationMessage, Feedback, KnowledgeStats, ReviewAction } from '../../types/knowledge'
import { explain } from './presentation'

type ReviewEvent = RealtimeEvents['kb.review.ready']

export function useKnowledgeChat(onScope: (ids: string[]) => void) {
  const conversations = shallowRef<Conversation[]>([])
  const messages = shallowRef<ConversationMessage[]>([])
  const activeId = ref('')
  const streamingId = ref('')
  const prompt = ref('')
  const loading = ref(false)
  const sending = ref(false)
  const loadError = ref('')
  const questionError = ref('')
  const notice = ref('')
  const stats = shallowRef<KnowledgeStats>()
  const lifetime = new AbortController()
  const reviews = new Map<string, ReviewEvent>()
  let sessionLoad: AbortController | undefined
  let stream: AbortController | undefined
  let localId = 0

  const active = computed(() => conversations.value.find(({ id }) => id === activeId.value))
  const lastAnswer = computed(() => [...messages.value].reverse().find(({ role }) => role === 'assistant'))

  function reviewFor(message: ConversationMessage): ConversationMessage {
    const review = reviews.get(message.id)
    if (!review || review.conversation_id !== message.conversation_id || message.review_result) return message
    return { ...message, review_status: 'ready', review_result: review.review_result }
  }

  function update(id: string, change: Partial<ConversationMessage>) {
    messages.value = messages.value.map((message) => message.id === id ? reviewFor({ ...message, ...change }) : message)
  }

  async function refreshSuggestions() {
    try {
      stats.value = await request('knowledgeStats', undefined, { signal: lifetime.signal })
    } catch {
      // The current conversation remains usable when recommendations are unavailable.
    }
  }

  async function refreshHistory() {
    const result = await request('listConversations', undefined, { signal: lifetime.signal })
    if (!lifetime.signal.aborted) conversations.value = result
  }

  async function fetchMessages(id: string) {
    sessionLoad?.abort()
    const controller = new AbortController()
    sessionLoad = controller
    loading.value = true
    loadError.value = ''
    try {
      const result = await request('listMessages', id, { signal: controller.signal })
      if (!controller.signal.aborted && activeId.value === id) messages.value = result.map(reviewFor)
    } catch (error) {
      if (!controller.signal.aborted) loadError.value = explain(error, '对话加载失败')
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  }

  async function select(conversation: Conversation) {
    if (sending.value) return
    activeId.value = conversation.id
    messages.value = []
    questionError.value = ''
    notice.value = ''
    onScope(conversation.selected_doc_ids)
    await fetchMessages(conversation.id)
  }

  async function load(preferredId = '') {
    loading.value = true
    loadError.value = ''
    try {
      await refreshHistory()
      const selected = conversations.value.find(({ id }) => id === preferredId) ?? conversations.value[0]
      if (selected) await select(selected)
    } catch (error) {
      if (!lifetime.signal.aborted) loadError.value = explain(error, '对话历史加载失败')
    } finally {
      if (!lifetime.signal.aborted) loading.value = false
    }
  }

  async function create(scope: string[]) {
    const conversation = await request('createConversation', { selected_doc_ids: scope }, { signal: lifetime.signal })
    conversations.value = [conversation, ...conversations.value]
    activeId.value = conversation.id
    messages.value = []
    return conversation.id
  }

  async function newConversation(scope: string[]) {
    if (sending.value || loading.value) return
    loading.value = true
    loadError.value = ''
    questionError.value = ''
    notice.value = ''
    try {
      await create(scope)
      prompt.value = ''
    } catch (error) {
      if (!lifetime.signal.aborted) loadError.value = explain(error, '无法新建对话')
    } finally {
      if (!lifetime.signal.aborted) loading.value = false
    }
  }

  async function send(scope: string[]) {
    const question = prompt.value.trim()
    if (!question || sending.value || loading.value) return
    const controller = new AbortController()
    stream = controller
    const { signal } = controller
    sending.value = true
    questionError.value = ''
    notice.value = ''
    const before = messages.value
    try {
      const id = activeId.value || await create(scope)
      signal.throwIfAborted()
      const defaults = {
        conversation_id: id, citations: [], review_status: 'none', review_result: null,
        latency_ms: 0, is_saved_note: false, feedback: '', created_at: new Date().toISOString(),
      } as const
      const questionId = `local-${++localId}`
      let answerId = `local-${++localId}`
      messages.value = [
        ...messages.value,
        { ...defaults, citations: [], id: questionId, role: 'user', content: question },
        { ...defaults, citations: [], id: answerId, role: 'assistant', content: '' },
      ]
      prompt.value = ''
      streamingId.value = answerId
      let content = ''
      for await (const event of streamChat({ conversation_id: id, question, selected_doc_ids: scope }, { signal })) {
        if (event.type === 'error') throw new ApiError(event.data.msg, event.data.code)
        if (event.type === 'citations') {
          update(answerId, { id: event.data.message_id, citations: event.data.citations })
          answerId = event.data.message_id
          streamingId.value = answerId
        } else if (event.type === 'delta') {
          content += event.data.text
          update(answerId, { content })
        } else if (event.type === 'done') {
          const evaluated = messages.value.find((message) => message.id === answerId)?.review_result
          update(answerId, { latency_ms: event.data.latency_ms, review_status: evaluated ? 'ready' : event.data.review_status })
        }
      }
      void refreshHistory().catch(() => {})
      void refreshSuggestions()
    } catch (error) {
      if (!lifetime.signal.aborted) {
        messages.value = before.map(reviewFor)
        if (!prompt.value) prompt.value = question
        if (signal.aborted) notice.value = '回答已停止'
        else questionError.value = explain(error, '问答失败，请重试')
      }
    } finally {
      if (stream === controller) {
        streamingId.value = ''
        sending.value = false
        stream = undefined
      }
    }
  }

  function applyReview(review: ReviewEvent) {
    reviews.set(review.message_id, review)
    if (review.conversation_id === activeId.value) update(review.message_id, {})
  }

  async function feedback(message: ConversationMessage, value: Feedback) {
    const result = await request('setFeedback', {
      id: message.id, body: { feedback: message.feedback === value ? '' : value },
    }, { signal: lifetime.signal })
    update(message.id, { feedback: result.feedback })
  }

  async function saveNote(message: ConversationMessage) {
    const result = await request('saveNote', message.id, { signal: lifetime.signal })
    update(message.id, { is_saved_note: result.is_saved_note })
  }

  async function reviewAction(message: ConversationMessage, action: ReviewAction) {
    const result = await request('reviewAction', { id: message.id, body: { action } }, { signal: lifetime.signal })
    update(message.id, { review_status: result.review_status })
  }

  function reloadMessages() {
    if (activeId.value && !sending.value) return fetchMessages(activeId.value)
    return load()
  }

  onUnmounted(() => {
    lifetime.abort()
    sessionLoad?.abort()
    stream?.abort()
  })

  return {
    active, activeId, conversations, messages, lastAnswer, streamingId, prompt, loading, sending,
    loadError, questionError, notice, stats, load, select, newConversation, send, applyReview, feedback,
    saveNote, reviewAction, reloadMessages, refreshSuggestions, stop: () => stream?.abort(),
  }
}
