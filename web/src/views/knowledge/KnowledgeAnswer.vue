<script setup lang="ts">
import { BookmarkPlus, ExternalLink, Link, Share2, ThumbsDown, ThumbsUp } from '@lucide/vue'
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
}>()

defineEmits<{
  cite: [citation: Citation]
  feedback: [value: Feedback]
  save: []
  share: []
}>()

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

        <div v-if="message.citations.length && !message.content" class="kb-citations kb-citations-early">
          <p><Link :size="14" aria-hidden="true" /> 引用来源 {{ message.citations.length }}</p>
          <button
            v-for="citation in message.citations"
            :key="citation.num"
            class="kb-citation"
            :data-related="related === citation.num"
            @mouseenter="related = citation.num"
            @mouseleave="related = undefined"
            @focus="related = citation.num"
            @blur="related = undefined"
            type="button"
            @click="$emit('cite', citation)"
          >
            <DocumentMark :kind="sourceType(citation.doc_title)" />
            <span class="kb-citation-title">{{ citation.doc_title }}</span>
          </button>
        </div>

        <p v-if="streaming && !message.content" class="kb-stream-status" role="status">
          {{ message.citations.length ? '已找到引用，正在生成回答…' : '正在检索文档…' }}
        </p>

        <AnswerContent v-if="message.content" :content="message.content" :citations="message.citations" :related="related" @highlight="related = $event" @cite="$emit('cite', $event)" />
        <div v-if="message.citations.length && message.content" class="kb-citations">
          <p><Link :size="14" aria-hidden="true" /> 引用来源 {{ message.citations.length }}</p>
          <button
            v-for="citation in message.citations"
            :key="citation.num"
            class="kb-citation"
            :data-related="related === citation.num"
            @mouseenter="related = citation.num"
            @mouseleave="related = undefined"
            @focus="related = citation.num"
            @blur="related = undefined"
            type="button"
            :aria-label="`定位原文 ${citation.doc_title}`"
            @click="$emit('cite', citation)"
          >
            <span class="kb-citation-top">
              <DocumentMark :kind="sourceType(citation.doc_title)" />
              <ExternalLink :size="14" aria-hidden="true" />
            </span>
            <span class="kb-citation-title">{{ citation.doc_title }}</span>
            <span class="kb-citation-snippet">{{ citation.snippet }}</span>
            <span class="kb-citation-location">{{ citationLocation(citation) }}</span>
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
          <button type="button" class="kb-plain" @click="$emit('share')"><Share2 :size="16" aria-hidden="true" /> 分享</button>
          <button type="button" class="kb-plain" :disabled="message.is_saved_note || busy" @click="$emit('save')">
            <BookmarkPlus :size="17" aria-hidden="true" /> {{ message.is_saved_note ? '已存为笔记' : '存为笔记' }}
          </button>
        </div>
      </footer>
    </div>
  </article>
</template>
