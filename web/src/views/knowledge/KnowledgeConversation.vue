<script setup lang="ts">
import { ArrowDown, ArrowRight, ArrowUp, BookOpen, History, Share2, Square, SquarePen } from '@lucide/vue'
import { nextTick, ref, watch } from 'vue'
import type { Citation, ConversationMessage, Feedback } from '../../types/knowledge'
import CopyFeedback from "../../components/CopyFeedback.vue"
import ModelSettings from './ModelSettings.vue'
import KnowledgeAnswer from './KnowledgeAnswer.vue'
import { clockTime } from './presentation'

const props = defineProps<{
  messages: ConversationMessage[]
  streamingId: string
  activeTitle?: string
  focusedMessage?: string
  active: boolean
  sending: boolean
  loading: boolean
  error: string
  notice: string
  selectedCount: number
  selectedCitation?: string
  citationMessageId?: string
  selectedTitle?: string
  selectedChunks: number
  busyIds: ReadonlySet<string>
}>()

const emit = defineEmits<{
  newConversation: []
  history: []
  share: []
  cite: [citation: Citation, messageId: string]
  review: [message: ConversationMessage]
  feedback: [message: ConversationMessage, value: Feedback]
  save: [message: ConversationMessage]
  send: []
  stop: []
  clearScope: []
  refresh: []
}>()

const prompt = defineModel<string>('prompt', { required: true })
const scroll = ref<HTMLDivElement>()
const composer = ref<HTMLTextAreaElement>()
const awayFromEnd = ref(false)
function updateScroll() {
  const pane = scroll.value
  if (pane) awayFromEnd.value = pane.scrollHeight - pane.scrollTop - pane.clientHeight > 115
}
function scrollToEnd() {
  const pane = scroll.value
  if (pane) pane.scrollTop = pane.scrollHeight
  updateScroll()
}
const suggestions = [
  '如何搭建标准评估集？',
  'Recall@K 和 NDCG 有什么区别？',
  '如何定位 RAG 回答中的引用？',
]

function selectPrompt(value: string) {
  prompt.value = value
  void nextTick(() => composer.value?.focus())
}

function keypress(event: KeyboardEvent) {
  if (event.key !== 'Enter' || event.shiftKey || event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  emit('send')
}

watch(() => props.messages, async (messages, previous) => {
  const pane = scroll.value
  if (!pane) return
  const nearEnd = pane.scrollHeight - pane.scrollTop - pane.clientHeight < 115
  const added = messages.length > previous.length && previous.length > 0
  if (nearEnd || added) {
    await nextTick()
    if (props.sending || previous.length > 0) pane.scrollTop = pane.scrollHeight
  }
})

</script>

<template>
  <section class="kb-conversation" aria-labelledby="page-title">
    <header class="kb-conversation-header">
      <div class="kb-conversation-title">
        <slot name="left-panel" />
        <span class="kb-muted kb-breadcrumb">知识库 /</span>
        <h1 id="page-title" :title="selectedTitle || activeTitle">{{ selectedTitle || activeTitle || '智能问答' }}</h1>
        <span v-if="selectedCount" class="kb-count kb-scope-summary">已选 {{ selectedCount }} 篇 · {{ selectedChunks }} 片段</span>
      </div>
      <div class="kb-conversation-controls">
        <ModelSettings />
        <button type="button" class="kb-button" :disabled="sending || loading" @click="$emit('newConversation')">
          <SquarePen :size="16" aria-hidden="true" /> 新建对话
        </button>
        <button type="button" class="kb-button" :disabled="sending || loading" @click="$emit('history')">
          <History :size="16" aria-hidden="true" /> 历史记录
        </button>
        <button type="button" class="kb-icon" aria-label="分享对话" title="分享对话" :disabled="!active || !messages.length || sending || loading" @click="$emit('share')">
          <Share2 :size="17" aria-hidden="true" />
        </button>
        <slot name="right-panel" />
      </div>
    </header>

    <div ref="scroll" class="kb-transcript" tabindex="0" @scroll.passive="updateScroll" :aria-label="activeTitle || '当前对话'">
      <p v-if="loading && !messages.length" class="kb-conversation-empty loading-placeholder" role="status">正在加载对话…</p>
      <div v-else-if="!messages.length" class="kb-conversation-empty">
        <BookOpen :size="24" aria-hidden="true" />
        <h2>从知识来源开始提问</h2>
        <p>在左侧勾选文档可限定引用范围。</p>
      </div>

      <template v-for="message in messages" :key="message.id">
        <article v-if="message.role === 'user'" class="kb-question" aria-label="你的提问">
          <p>{{ message.content }}</p>
          <div>
            <time :datetime="message.created_at">{{ clockTime(message.created_at) }}</time>
            <CopyFeedback class="kb-icon" :value="message.content" label="复制提问" icon-only />
          </div>
        </article>
        <KnowledgeAnswer
          v-else
          :message="message"
          :selected-citation="message.id === citationMessageId ? selectedCitation : undefined"
          :data-result="message.id === focusedMessage || undefined"
          :streaming="message.id === streamingId"
          :busy="busyIds.has(message.id)"
          @cite="$emit('cite', $event, message.id)"
          @review="$emit('review', message)"
          @feedback="$emit('feedback', message, $event)"
          @save="$emit('save', message)"
          @share="$emit('share')"
        />
      </template>
    </div>

    <div class="kb-composer-area">
      <button v-if="awayFromEnd && messages.length" type="button" class="kb-button kb-return" @click="scrollToEnd"><ArrowDown :size="14" />回到底部</button>
      <div v-show="!prompt.trim()" class="kb-suggested" role="group" aria-label="你可能还想问">
        <span>你可能还想问</span>
        <button v-for="question in suggestions" :key="question" type="button" :disabled="sending" @click="selectPrompt(question)">
          {{ question }} <ArrowRight :size="13" aria-hidden="true" />
        </button>
      </div>
      <div v-if="error" class="kb-error kb-composer-error" role="alert">
        {{ error }}
        <button v-if="!messages.length" type="button" class="kb-plain" @click="$emit('refresh')">重试</button>
      </div>
      <p v-else-if="notice" class="kb-muted" role="status">{{ notice }}</p>
      <form class="kb-composer" @submit.prevent="$emit('send')">
        <textarea
          ref="composer"
          v-model="prompt"
          aria-label="向知识库提问"
          placeholder="继续提问，AI 将基于已导入文档回答…"
          rows="2"
          @keydown="keypress"
        />
        <div class="kb-composer-actions">
          <div class="kb-scope">
            <BookOpen :size="17" aria-hidden="true" />
            {{ selectedCount ? '引用范围 ' + selectedCount + ' 篇' : '全部索引文档' }}
            <button v-if="selectedCount" type="button" class="kb-plain" aria-label="清除引用范围" @click="$emit('clearScope')">清除</button>
          </div>
          <button v-if="sending" type="button" class="kb-send" aria-label="停止回答" title="停止回答" @click="$emit('stop')">
            <Square :size="16" aria-hidden="true" />
          </button>
          <button v-else type="submit" class="kb-send" aria-label="发送问题" title="发送问题" :disabled="!prompt.trim() || loading">
            <ArrowUp :size="20" aria-hidden="true" />
          </button>
        </div>
      </form>
      <div class="kb-composer-note"><span>重要内容请核对原文引用。</span><span>Enter 发送 · Shift+Enter 换行</span></div>
    </div>
  </section>
</template>
