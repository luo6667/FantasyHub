<script setup lang="ts">
import { BookmarkPlus, ClipboardCheck, ExternalLink, Link, Share2, ThumbsDown, ThumbsUp } from '@lucide/vue'
import { computed, ref } from 'vue'
import brandMark from '../../assets/fantasy-hub-mark.png'
import type { Citation, ConversationMessage, Feedback } from '../../types/knowledge'
import CopyFeedback from "../../components/CopyFeedback.vue"
import AnswerContent from './AnswerContent.vue'
import DocumentMark from '../../components/DocumentMark.vue'
import { citationLocation, clockTime, sourceType } from './presentation'

const related = ref<number>()
const props = defineProps<{
  message: ConversationMessage
  streaming?: boolean
  readonly?: boolean
  busy?: boolean
  selectedCitation?: string
}>()

defineEmits<{
  cite: [citation: Citation]
  feedback: [value: Feedback]
  save: []
  review: []
  share: []
}>()

const selectedNumber = computed(() => props.message.citations.find(source => source.chunk_id === props.selectedCitation)?.num)
const sources = computed(() => new Set(props.message.citations.map(({ doc_id }) => doc_id)).size)
</script>

<template>
  <article class="kb-answer" :data-streaming="streaming || undefined" aria-label="Fantasy Hub AI 的回答">
    <div class="kb-answer-avatar"><img :src="brandMark" alt="" width="40" height="40" /></div>
    <div class="kb-answer-card">
      <div class="kb-answer-body">
        <header class="kb-answer-header">
          <h2>Fantasy Hub AI</h2>
          <time :datetime="message.created_at">{{ clockTime(message.created_at) }}</time>
        </header>
        <p v-if="sources" class="kb-answer-sources"><Link :size="13" aria-hidden="true" /> 已引用 {{ sources }} 篇文档</p>

        <p v-if="streaming && !message.content" class="kb-stream-status" role="status">
          {{ message.citations.length ? '已找到引用，正在生成回答…' : '正在检索文档…' }}
        </p>

        <AnswerContent v-if="message.content" :content="message.content" :citations="message.citations" :related="related ?? selectedNumber" @highlight="related = $event" @cite="$emit('cite', $event)" />
        <div v-if="message.citations.length" class="kb-citations" :class="{ 'kb-citations-early': !message.content }">
          <p>
            <Link :size="14" aria-hidden="true" /> 引用来源 {{ message.citations.length }}
            <span v-if="!readonly" class="kb-citation-hint">点击卡片查看引用详情</span>
          </p>
          <button
            v-for="citation in message.citations"
            :key="citation.num"
            class="kb-citation"
            :data-related="related === citation.num || selectedNumber === citation.num"
            :aria-pressed="readonly ? undefined : selectedNumber === citation.num"
            @mouseenter="related = citation.num"
            @mouseleave="related = undefined"
            @focus="related = citation.num"
            @blur="related = undefined"
            type="button"
            :aria-label="`查看引用 ${citation.num} ${citation.doc_title}`"
            @click="$emit('cite', citation)"
          >
            <DocumentMark v-if="!message.content" :kind="sourceType(citation.doc_title)" />
            <span v-else class="kb-citation-top">
              <DocumentMark :kind="sourceType(citation.doc_title)" />
              <ExternalLink :size="14" aria-hidden="true" />
            </span>
            <span class="kb-citation-title" :title="citation.doc_title">{{ citation.doc_title }} · #{{ citation.num }}</span>
            <span v-if="message.content" class="kb-citation-snippet">{{ citation.snippet }}</span>
            <span v-if="message.content" class="kb-citation-location">{{ citationLocation(citation) }}</span>
          </button>
        </div>
      </div>

      <footer v-if="!streaming && !readonly" class="kb-answer-actions">
        <div>
          <button type="button" class="kb-icon" aria-label="点赞" title="点赞" :disabled="busy" :aria-pressed="message.feedback === 'up'" @click="$emit('feedback', 'up')"><ThumbsUp :size="17" /></button>
          <button type="button" class="kb-icon" aria-label="点踩" title="点踩" :disabled="busy" :aria-pressed="message.feedback === 'down'" @click="$emit('feedback', 'down')"><ThumbsDown :size="17" /></button>
          <CopyFeedback class="kb-icon" :value="message.content" label="复制回答" icon-only />
        </div>
        <div>
          <button v-if="message.review_status !== 'none'" type="button" class="kb-plain" @click="$emit('review')">
            <ClipboardCheck :size="16" aria-hidden="true" /> 评审
          </button>
          <button type="button" class="kb-plain" @click="$emit('share')"><Share2 :size="16" aria-hidden="true" /> 分享</button>
          <button type="button" class="kb-plain" :disabled="message.is_saved_note || busy" @click="$emit('save')">
            <BookmarkPlus :size="17" aria-hidden="true" /> {{ message.is_saved_note ? '已存为笔记' : '存为笔记' }}
          </button>
        </div>
      </footer>
    </div>
  </article>
</template>
