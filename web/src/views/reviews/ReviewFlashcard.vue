<script setup lang="ts">
import { ArrowRight, BookOpenText, Eye, FileText, Lightbulb, Pencil, RotateCcw, SquareCheck } from '@lucide/vue'
import { ref } from 'vue'
import type { ReviewCard, ReviewRating, ReviewSource } from '../../types/reviews'
import { difficultyLabels, masteryInfo, ratings } from './presentation'

defineProps<{
  card: ReviewCard
  source?: ReviewSource
  flipped: boolean
  busy: boolean
  loading: boolean
  pressedRating?: ReviewRating
}>()

defineEmits<{
  flip: []
  source: []
  rate: [value: ReviewRating]
  edit: []
  master: []
}>()

const face = ref<HTMLButtonElement>()
defineExpose({ focus: () => face.value?.focus({ preventScroll: true }) })
</script>

<template>
  <div class="rv-card">
    <article class="rv-flashcard" :data-card-id="card.id" :data-flipped="flipped" aria-label="当前复习卡片">
      <header class="rv-card-meta">
        <div>
          <span v-if="source" class="rv-pill rv-card-source" :title="source.title"><FileText :size="14" aria-hidden="true" />{{ source.title }}</span>
          <span v-if="card.heading_path" class="rv-pill">{{ card.heading_path }}</span>
          <span v-for="tag in card.tags.slice(0, 2)" :key="tag" class="rv-pill rv-tag">{{ tag }}</span>
        </div>
        <button v-if="card.chunk_id" type="button" class="rv-link" @click="$emit('source')">
          来源定位 <ArrowRight :size="15" aria-hidden="true" />
        </button>
      </header>
      <button
        ref="face"
        type="button"
        class="rv-card-face"
        :aria-controls="'review-card-answer-' + card.id"
        :aria-expanded="flipped"
        :aria-label="(flipped ? '收起答案，' : '翻看答案，') + card.question"
        @click="$emit('flip')"
      >
        <span class="rv-face-label">正面 · 概念问答</span>
        <span class="rv-question">{{ card.question }}</span>
        <span class="rv-face-info">
          <span v-if="card.hint"><Lightbulb :size="16" aria-hidden="true" />{{ card.hint }}</span>
          <span>难度 · {{ difficultyLabels[card.difficulty] }}</span>
        </span>
        <span class="rv-flip-button">
          <RotateCcw v-if="flipped" :size="17" aria-hidden="true" />
          <BookOpenText v-else :size="17" aria-hidden="true" />
          {{ flipped ? '收起答案' : '翻看答案' }} <kbd>空格</kbd>
        </span>
      </button>
      <section :id="'review-card-answer-' + card.id" class="animated-fold" :data-open="flipped" :inert="!flipped" aria-label="参考答案">
        <div class="animated-fold-inner"><div class="rv-card-answer">
        <p>{{ card.answer }}</p>
        <div>
          <button v-if="card.chunk_id" type="button" class="rv-link" @click="$emit('source')">
            <FileText :size="14" aria-hidden="true" /> {{ source?.title || '查看引用原文' }}
          </button>
          <span><Eye :size="15" aria-hidden="true" /> 已看过答案</span>
        </div>
        </div></div>
      </section>
    </article>

    <div class="rv-ratings" role="group" aria-label="复习评分">
      <button
        v-for="rating in ratings"
        :key="rating.value"
        :data-rating="rating.value"
        class="rv-rating"
        :data-key-pressed="pressedRating === rating.value"
        type="button"
        :disabled="!flipped || busy || loading"
        @click="$emit('rate', rating.value)"
      >
        <component :is="rating.icon" :size="30" aria-hidden="true" />
        <span><strong>{{ rating.label }}</strong><small>{{ rating.description }}</small></span>
        <kbd>{{ rating.key }}</kbd>
      </button>
    </div>

    <div class="rv-card-controls">
      <p>空格翻卡 · 1 / 2 / 3 评分 · ← / → 切换</p>
      <div>
        <button type="button" class="rv-link" :disabled="busy" @click="$emit('edit')"><Pencil :size="14" aria-hidden="true" />编辑卡片</button>
        <button type="button" class="rv-link" :disabled="busy || card.mastery_state === 'mastered'" @click="$emit('master')">
          <SquareCheck :size="15" aria-hidden="true" />{{ card.mastery_state === 'mastered' ? masteryInfo.mastered.label : '标记为已掌握' }}
        </button>
      </div>
    </div>
  </div>
</template>
