<script setup lang="ts">
import { PanelLeftOpen, PanelRightOpen } from '@lucide/vue'
import { ElDialog, ElInput, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/input/style/css'
import 'element-plus/es/components/message/style/css'
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { request } from '../../api'
import { useMock } from '../../api/config'
import { queryText } from '../../router/query'
import { useWorkbenchEvents } from '../../stores/useWorkbenchEvents'
import type { Citation, Conversation, ConversationMessage, Feedback, ReviewAction } from '../../types/knowledge'
import KnowledgeConversation from './KnowledgeConversation.vue'
import KnowledgeReview from './KnowledgeReview.vue'
import CopyFeedback from "../../components/CopyFeedback.vue"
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
  loadError, questionError, notice,
} = chat
const historyOpen = ref(false)
const shareOpen = ref(false)
const shareLoading = ref(false)
const shareError = ref('')
const shareUrl = ref('')
const citation = shallowRef<Citation>()
const citationMessageId = ref('')
const inspectedAnswer = computed(() => messages.value.find(({ id }) => id === citationMessageId.value) ?? lastAnswer.value)
const reviewMessageId = ref('')
const reviewMessage = computed(() => messages.value.find(({ id }) => id === reviewMessageId.value))
const selectedDocuments = computed(() => documents.documents.value.filter(({ id }) => selected.value.includes(id)))
const selectedTitle = computed(() => selectedDocuments.value.length === 1 ? selectedDocuments.value[0]?.title : undefined)
const selectedChunks = computed(() => selectedDocuments.value.reduce((total, doc) => total + doc.chunk_count, 0))

const panelStorageKey = 'fantasy-hub.knowledge.desktop-panels'
function readDesktopPanels() {
  try {
    const saved = JSON.parse(localStorage.getItem(panelStorageKey) ?? 'null') as { left?: unknown; right?: unknown } | null
    return { left: saved?.left !== false, right: saved?.right !== false }
  } catch {
    return { left: true, right: true }
  }
}
const desktopPanels = readDesktopPanels()
const narrow = matchMedia('(width < 1100px)')
const leftOpen = ref(!narrow.matches && desktopPanels.left)
const rightOpen = ref(!narrow.matches && desktopPanels.right)
const reviewTab = ref<'overview' | 'citation'>('overview')

function setPanel(side: 'left' | 'right', open: boolean, restoreFocus = false) {
  const panel = side === 'left' ? leftOpen : rightOpen
  if (narrow.matches) {
    if (open) (side === 'left' ? rightOpen : leftOpen).value = false
  } else {
    desktopPanels[side] = open
    try {
      localStorage.setItem(panelStorageKey, JSON.stringify(desktopPanels))
    } catch {
      // The current view still works when local storage is disabled.
    }
  }
  panel.value = open
  if (restoreFocus) {
    const id = open ? 'kb-close-' + side : 'kb-open-' + side
    void nextTick(() => document.getElementById(id)?.focus())
  }
}

function openCitation(source: Citation, messageId = inspectedAnswer.value?.id) {
  citationMessageId.value = messageId ?? ''
  citation.value = source
  reviewTab.value = 'citation'
  if (!rightOpen.value) setPanel('right', true, narrow.matches)
}

function fitPanels() {
  leftOpen.value = !narrow.matches && desktopPanels.left
  rightOpen.value = !narrow.matches && desktopPanels.right
}

function onPanelShortcut(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing || event.repeat ||
      !event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return
  if (event.key !== '[' && event.key !== ']') return
  const target = event.target instanceof HTMLElement ? event.target : null
  if (target?.closest('[role="dialog"]')) return
  const editing = target?.isContentEditable || Boolean(target?.closest('input, textarea, [role="textbox"]'))
  const side = event.key === '[' ? 'left' : 'right'
  const open = side === 'left' ? leftOpen.value : rightOpen.value
  const navigation = (window as Window & {
    navigation?: { canGoBack: boolean; canGoForward: boolean; entries(): unknown[] }
  }).navigation
  const hasUnlistedHistory = history.length > (navigation?.entries().length ?? 1)
  const canNavigate = hasUnlistedHistory || (side === 'left' ? navigation?.canGoBack : navigation?.canGoForward)
  if (!editing && canNavigate) return
  event.preventDefault()
  const inputWouldBeHidden = open
    ? Boolean(target?.closest('#kb-' + side + '-panel'))
    : narrow.matches && Boolean(target?.closest('.kb-side'))
  setPanel(side, !open, !editing || inputWouldBeHidden)
}

watch(activeId, () => {
  citation.value = undefined
  citationMessageId.value = ''
  reviewMessageId.value = ''
  reviewTab.value = 'overview'
})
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
  narrow.addEventListener('change', fitPanels)
  window.addEventListener('keydown', onPanelShortcut)
})

onUnmounted(() => {
  lifetime.abort()
  narrow.removeEventListener('change', fitPanels)
  window.removeEventListener('keydown', onPanelShortcut)
})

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

function review(action: ReviewAction) {
  const message = reviewMessage.value
  if (message) return changeMessage(message, () => chat.reviewAction(message, action))
}

function save(message: ConversationMessage) {
  return changeMessage(message, () => chat.saveNote(message))
}

</script>

<template>
  <div class="knowledge-workbench" :data-left-open="leftOpen" :data-right-open="rightOpen">
    <div id="kb-left-panel" class="kb-side kb-side-left" :inert="!leftOpen">
      <KnowledgeSources
        :documents="documents.documents.value"
        :selected="selected"
        :loading="documents.loading.value"
        :error="documents.error.value"
        @collapse="setPanel('left', false, true)"
        @toggle="documents.toggle"
        @select-many="documents.setSelected"
        @refresh="documents.load"
      />
    </div>
    <KnowledgeConversation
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
      :selected-citation="citation?.chunk_id"
      :citation-message-id="citationMessageId"
      :selected-title="selectedTitle"
      :selected-chunks="selectedChunks"
      :busy-ids="busyIds"
      @send="scopeUnavailable ? ElMessage.warning('所选文档尚不可用，请等待索引完成或清除引用范围') : chat.send(selected)"
      @stop="chat.stop"
      @clear-scope="selected = []"
      @new-conversation="scopeUnavailable ? ElMessage.warning('请先清除不可用的引用范围') : chat.newConversation(selected)"
      @history="historyOpen = true"
      @share="openShare"
      @cite="openCitation"
      @review="reviewMessageId = $event.id"
      @feedback="feedback"
      @save="save"
      @refresh="chat.reloadMessages"
    >
      <template #left-panel>
        <button v-if="!leftOpen" id="kb-open-left" type="button" class="kb-icon kb-panel-toggle"
          aria-label="展开文档栏" aria-keyshortcuts="Meta+[" title="展开文档栏（⌘[）" aria-controls="kb-left-panel" :aria-expanded="leftOpen"
          @click="setPanel('left', true, true)">
          <PanelLeftOpen :size="18" aria-hidden="true" />
        </button>
      </template>
      <template #right-panel>
        <button v-if="!rightOpen" id="kb-open-right" type="button" class="kb-icon kb-panel-toggle"
          aria-label="展开引用栏" aria-keyshortcuts="Meta+]" title="展开引用栏（⌘]）" aria-controls="kb-right-panel" :aria-expanded="rightOpen"
          @click="setPanel('right', true, true)">
          <PanelRightOpen :size="18" aria-hidden="true" />
        </button>
      </template>
    </KnowledgeConversation>
    <div id="kb-right-panel" class="kb-side kb-side-right" :inert="!rightOpen">
      <KnowledgeReview
        v-model:tab="reviewTab"
        :messages="messages"
        :citations="inspectedAnswer?.citations ?? []"
        :source="citation"
        :documents="documents.documents.value"
        :open="rightOpen"
        @cite="openCitation"
        @collapse="setPanel('right', false, true)"
      />
    </div>
    <button v-if="leftOpen || rightOpen" class="kb-side-backdrop" type="button" aria-label="关闭侧栏"
      @click="setPanel(leftOpen ? 'left' : 'right', false, true)" />

    <ElDialog :model-value="Boolean(reviewMessage)" title="回答评审" width="min(32rem, calc(100vw - 2rem))"
      append-to-body @update:model-value="open => { if (!open) reviewMessageId = '' }">
      <div v-if="reviewMessage" class="kb-form">
        <p v-if="reviewMessage.review_status === 'pending'" role="status">
          正在核查引用与事实一致性。
          <button type="button" class="kb-plain" @click="chat.reloadMessages">刷新评审</button>
        </p>
        <template v-else-if="reviewMessage.review_result">
          <dl class="kb-answer-review-stats">
            <div><dt>可信度</dt><dd>{{ reviewMessage.review_result.score }} / 100</dd></div>
            <div><dt>引用核查</dt><dd>{{ reviewMessage.review_result.citation_verified }} / {{ reviewMessage.review_result.citation_total }}</dd></div>
            <div><dt>事实一致性</dt><dd>{{ { pass: '通过', warning: '需复核', fail: '存在不一致' }[reviewMessage.review_result.consistency] }}</dd></div>
          </dl>
          <p>{{ reviewMessage.review_result.summary }}</p>
          <ul v-if="reviewMessage.review_result.warnings.length" class="kb-answer-review-warnings">
            <li v-for="(warning, index) in reviewMessage.review_result.warnings" :key="index">{{ warning.claim }}</li>
          </ul>
          <div class="kb-dialog-actions">
            <button type="button" class="kb-button" :disabled="busyIds.has(reviewMessage.id) || reviewMessage.review_status === 'needs_edit'"
              @click="review('needs_edit')">{{ reviewMessage.review_status === 'needs_edit' ? '已标记需要修改' : '需要修改' }}</button>
            <button type="button" class="kb-button kb-primary" :disabled="busyIds.has(reviewMessage.id) || reviewMessage.review_status === 'approved'"
              @click="review('approve')">{{ reviewMessage.review_status === 'approved' ? '已通过' : '标记通过' }}</button>
          </div>
        </template>
        <p v-else class="kb-muted">{{ reviewMessage.review_status === 'failed' ? '这条回答的评审失败了。' : '这条回答暂无评审结果。' }}</p>
      </div>
    </ElDialog>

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
          <CopyFeedback class="kb-button kb-primary" :value="shareUrl" label="复制链接" />
        </div>
      </div>
    </ElDialog>
  </div>
</template>
