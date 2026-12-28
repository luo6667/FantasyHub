<script setup lang="ts">
import { ElDialog, ElInput, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/input/style/css'
import 'element-plus/es/components/message/style/css'
import { onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { request } from '../../api'
import { useMock } from '../../api/config'
import { queryText } from '../../router/query'
import { useWorkbenchEvents } from '../../stores/useWorkbenchEvents'
import type { Citation, Conversation, ConversationMessage, Feedback, ReviewAction } from '../../types/knowledge'
import SourceExcerptDialog from '../../components/SourceExcerptDialog.vue'
import KnowledgeConversation from './KnowledgeConversation.vue'
import KnowledgeReview from './KnowledgeReview.vue'
import KnowledgeSources from './KnowledgeSources.vue'
import { explain, isWebUrl } from './presentation'
import { useKnowledgeChat } from './useKnowledgeChat'
import { useKnowledgeDocuments } from './useKnowledgeDocuments'

const documents = useKnowledgeDocuments()
const route = useRoute()
const chat = useKnowledgeChat((ids) => { documents.selected.value = [...ids] })
const { selected, scopeUnavailable } = documents
const {
  active, activeId, conversations, messages, lastAnswer, streamingId, prompt, loading, sending,
  loadError, questionError, notice, stats,
} = chat
const historyOpen = ref(false)
const shareOpen = ref(false)
const shareLoading = ref(false)
const shareError = ref('')
const shareUrl = ref('')
const citation = shallowRef<Citation>()
const conversation = ref<InstanceType<typeof KnowledgeConversation>>()
const busyIds = reactive(new Set<string>())
const lifetime = new AbortController()

useWorkbenchEvents((event) => {
  if (event.type === 'review.cards.ready') void documents.load()
  if (event.type === 'kb.doc.status') documents.applyStatus(event.data)
  if (event.type === 'kb.review.ready') chat.applyReview(event.data)
})

let pendingConversation = ''
watch(() => route.query.conversation, (value) => {
  pendingConversation = queryText(value)
  applyNavigation()
})
watch(sending, applyNavigation)

function applyNavigation() {
  if (sending.value || !pendingConversation) return
  const id = pendingConversation
  pendingConversation = ''
  if (id !== activeId.value) void chat.load(id)
}

onMounted(() => {
  void documents.load()
  void chat.load(queryText(route.query.conversation))
  void chat.refreshSuggestions()
})

onUnmounted(() => lifetime.abort())

async function openShare() {
  if (!activeId.value || sending.value || !messages.value.length) return
  shareOpen.value = true
  shareLoading.value = true
  shareError.value = ''
  shareUrl.value = ''
  try {
    const response = await request('shareConversation', activeId.value, { signal: lifetime.signal })
    const url = new URL(response.url, window.location.href).href
    if (!isWebUrl(url)) throw new Error('分享链接格式无效')
    shareUrl.value = url
  } catch (error) {
    if (!lifetime.signal.aborted) shareError.value = explain(error, '无法生成分享链接')
  } finally {
    shareLoading.value = false
  }
}

async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value)
    ElMessage.success('已复制')
  } catch {
    ElMessage.warning('剪贴板不可用，请手动选择并复制文本。')
  }
}

function select(item: Conversation) {
  historyOpen.value = false
  if (activeId.value !== item.id) void chat.select(item)
}

async function changeMessage(message: ConversationMessage, action: () => Promise<void>) {
  if (busyIds.has(message.id)) return
  busyIds.add(message.id)
  try {
    await action()
  } catch (error) {
    if (!lifetime.signal.aborted) ElMessage.error(explain(error, '操作失败，请重试'))
  } finally {
    busyIds.delete(message.id)
  }
}

function feedback(message: ConversationMessage, value: Feedback) {
  return changeMessage(message, () => chat.feedback(message, value))
}

function save(message: ConversationMessage) {
  return changeMessage(message, () => chat.saveNote(message))
}

function review(action: ReviewAction) {
  const message = lastAnswer.value
  if (message) return changeMessage(message, () => chat.reviewAction(message, action))
}
</script>

<template>
  <div class="knowledge-workbench">
    <KnowledgeSources
      :documents="documents.documents.value"
      :selected="selected"
      :loading="documents.loading.value"
      :error="documents.error.value"
      @toggle="documents.toggle"
      @select-many="documents.setSelected"
      @refresh="documents.load"
    />
    <KnowledgeConversation
      ref="conversation"
      v-model:prompt="prompt"
      :messages="messages"
      :streaming-id="streamingId"
      :active-title="active?.title"
      :focused-message="queryText(route.query.message)"
      :active="Boolean(active)"
      :sending="sending"
      :loading="loading"
      :error="questionError || loadError"
      :notice="notice"
      :selected-count="selected.length"
      :busy-ids="busyIds"
      @send="scopeUnavailable ? ElMessage.warning('所选文档尚不可用，请等待索引完成或清除引用范围') : chat.send(selected)"
      @stop="chat.stop"
      @clear-scope="selected = []"
      @new-conversation="scopeUnavailable ? ElMessage.warning('请先清除不可用的引用范围') : chat.newConversation(selected)"
      @history="historyOpen = true"
      @share="openShare"
      @cite="citation = $event"
      @feedback="feedback"
      @save="save"
      @copy="copy"
      @refresh="chat.reloadMessages"
    />
    <KnowledgeReview
      :answer="lastAnswer"
      :messages="messages"
      :suggestions="stats"
      :selected="selected"
      :streaming="sending"
      :busy="Boolean(lastAnswer && busyIds.has(lastAnswer.id))"
      @cite="citation = $event"
      @review="review"
      @document="documents.toggle"
      @prompt="conversation?.selectPrompt($event)"
      @refresh="chat.reloadMessages"
    />

    <SourceExcerptDialog v-if="citation" :key="citation.chunk_id" :source="citation" @close="citation = undefined" />

    <ElDialog v-model="historyOpen" title="历史记录" width="min(34rem, calc(100vw - 2rem))" append-to-body>
      <p v-if="!conversations.length" class="kb-muted">还没有历史对话。</p>
      <ul v-else class="kb-history">
        <li v-for="item in conversations" :key="item.id">
          <button type="button" :aria-current="item.id === activeId" @click="select(item)">
            <strong>{{ item.title }}</strong>
            <span>{{ new Date(item.updated_at).toLocaleString('zh-CN', { hour12: false }) }}</span>
          </button>
        </li>
      </ul>
    </ElDialog>

    <ElDialog v-model="shareOpen" title="分享对话" width="min(33rem, calc(100vw - 2rem))" append-to-body>
      <p v-if="shareLoading" class="kb-muted" role="status">正在生成只读链接…</p>
      <p v-else-if="shareError" class="kb-error" role="alert">{{ shareError }}</p>
      <div v-else-if="shareUrl" class="kb-form">
        <label for="kb-share-url">只读链接</label>
        <ElInput id="kb-share-url" :model-value="shareUrl" readonly />
        <p v-if="useMock" class="kb-muted">此链接可在生成它的浏览器中打开。</p>
        <div class="kb-dialog-actions">
          <a class="kb-button" :href="shareUrl" target="_blank" rel="noopener noreferrer">打开分享页</a>
          <button type="button" class="kb-button kb-primary" @click="copy(shareUrl)">复制链接</button>
        </div>
      </div>
    </ElDialog>
  </div>
</template>
