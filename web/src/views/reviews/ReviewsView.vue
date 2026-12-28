<script setup lang="ts">
import { ArrowRight, ChevronDown, Clock3, LibraryBig } from '@lucide/vue'
import { ElDialog, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/message/style/css'
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import SourceExcerptDialog from '../../components/SourceExcerptDialog.vue'
import type { EditReviewCard, ReviewCard, ReviewRating } from '../../types/reviews'
import ReviewDashboard from './ReviewDashboard.vue'
import ReviewEditor from './ReviewEditor.vue'
import ReviewFlashcard from './ReviewFlashcard.vue'
import ReviewRecords from './ReviewRecords.vue'
import ReviewSources from './ReviewSources.vue'
import { errorText, ratings } from './presentation'
import { useReviewSession } from './useReviewSession'
import './reviews.css'

const {
  sources, visibleSources, stats, sourceId, source, currentSource, filter, query,
  remaining, current, flipped, completed, total, position, elapsed, loading, busy,
  error, metaError, actionError, notice, refresh, rate, edit, move, restart,
} = useReviewSession()

const pressedRating = ref<ReviewRating>()
const flashcard = ref<InstanceType<typeof ReviewFlashcard>>()
const editor = shallowRef<ReviewCard>()
const excerpt = shallowRef<{ chunk_id: string; doc_title: string; heading_path: string }>()
const recordsOpen = ref(false)
const totalCards = computed(() => sources.value.reduce((sum, item) => sum + item.card_count, 0))

function hideLeavingCard(element: Element) {
  element.setAttribute('inert', '')
  element.setAttribute('aria-hidden', 'true')
}

async function focusFace() {
  await nextTick()
  flashcard.value?.focus()
}

function flip() {
  if (current.value && !busy.value) flipped.value = !flipped.value
}

async function navigate(step: 1 | -1) {
  move(step)
  await focusFace()
}

async function grade(rating: ReviewRating, keyboard = false) {
  if (pressedRating.value) return
  const cardId = current.value?.id
  if (keyboard && !matchMedia('(prefers-reduced-motion: reduce)').matches) {
    pressedRating.value = rating
    await new Promise((resolve) => setTimeout(resolve, 110))
    pressedRating.value = undefined
  }
  if (cardId === current.value?.id && await rate(rating)) await focusFace()
}

async function markMastered() {
  const card = current.value
  if (!card || busy.value || card.mastery_state === 'mastered') return
  try {
    await edit(card, { mastery_state: 'mastered' })
    await focusFace()
  } catch (problem) {
    if (!(problem instanceof DOMException && problem.name === 'AbortError')) {
      ElMessage.error(errorText(problem, '无法标记为已掌握'))
    }
  }
}

async function saveEdit(changes: EditReviewCard) {
  if (!editor.value) return
  await edit(editor.value, changes)
  ElMessage.success('卡片已更新')
}

function openExcerpt() {
  if (current.value?.chunk_id) {
    excerpt.value = {
      chunk_id: current.value.chunk_id,
      doc_title: currentSource.value?.title ?? '引用文档',
      heading_path: current.value.heading_path,
    }
  }
}

function shortcuts(event: KeyboardEvent) {
  if (event.repeat || event.isComposing || event.ctrlKey || event.metaKey || event.altKey || event.defaultPrevented ||
      editor.value || excerpt.value || recordsOpen.value || !current.value || busy.value || pressedRating.value) return
  const target = event.target instanceof Element ? event.target : null
  if (target?.closest('input, textarea, select, [contenteditable]:not([contenteditable="false"]), [role="textbox"], [role="dialog"]')) return

  if ((event.key === ' ' || event.code === 'Space') && !target?.closest('button, a, summary, [role="button"]')) {
    event.preventDefault()
    flip()
    return
  }
  if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
    event.preventDefault()
    void navigate(event.key === 'ArrowRight' ? 1 : -1)
    return
  }
  const rating = ratings.find(({ key }) => key === event.key)
  if (rating && flipped.value) {
    event.preventDefault()
    void grade(rating.value, true)
  }
}

onMounted(() => window.addEventListener('keydown', shortcuts))
onUnmounted(() => window.removeEventListener('keydown', shortcuts))
</script>

<template>
  <div class="reviews-workbench">
    <ReviewSources
      v-model:query="query"
      :visible="visibleSources"
      :total="totalCards"
      :selected="sourceId"
      :filter="filter"
      :busy="busy"
      @select="sourceId = $event"
      @filter="filter = $event"
    />

    <section class="rv-center" aria-labelledby="page-title">
      <header class="rv-center-heading">
        <div><h1 id="page-title">复习卡片</h1><p>根据遗忘曲线安排下一次复习</p></div>
        <label class="rv-source-select">
          <LibraryBig :size="17" aria-hidden="true" />
          <select v-model="sourceId" aria-label="选择复习来源" :disabled="busy">
            <option value="">全部来源 · {{ totalCards }} 张</option>
            <option v-for="item in sources" :key="item.doc_id" :value="item.doc_id">{{ item.title }}</option>
          </select>
          <ChevronDown :size="15" aria-hidden="true" />
        </label>
      </header>

      <div class="rv-session">
        <div v-if="total" class="rv-session-progress">
          <span v-if="current">第 {{ position }} / {{ total }} 张</span>
          <span v-else>本轮完成 {{ completed }} / {{ total }} 张</span>
          <progress :value="completed" :max="total" aria-label="本轮复习进度"></progress>
          <span class="rv-elapsed"><Clock3 :size="15" aria-hidden="true" /> 已用 {{ elapsed }}</span>
          <button
            v-if="current"
            type="button"
            class="rv-link rv-skip"
            :disabled="remaining.length < 2 || busy"
            @click="navigate(1)"
          >跳过本卡 <ArrowRight :size="15" aria-hidden="true" /></button>
        </div>

        <div v-if="error || metaError || actionError" class="rv-notice rv-error" role="alert">
          <span>{{ actionError || error || metaError }}</span>
          <button v-if="error || metaError" type="button" class="rv-button" @click="refresh">重试</button>
        </div>
        <p v-else-if="notice" class="rv-notice" role="status">{{ notice }}</p>

        <div class="rv-card-stage">
          <Transition name="review-card" @before-leave="hideLeavingCard">
            <ReviewFlashcard
              v-if="current"
              :key="current.id"
              ref="flashcard"
              :pressed-rating="pressedRating"
              :card="current"
              :source="currentSource"
              :flipped="flipped"
              :busy="busy"
              :loading="loading"
              @flip="flip"
              @source="openExcerpt"
              @rate="grade"
              @edit="editor = current"
              @master="markMastered"
            />
          </Transition>
        </div>
        <p v-if="!current && loading" class="rv-empty loading-placeholder" role="status">正在加载卡片…</p>
        <div v-else-if="!current && !error" class="rv-empty">
          <h2>{{ completed ? '这一轮已完成' : query.trim() ? '没有匹配的卡片' : filter === 'due' ? '暂无待复习卡片' : '暂无复习卡片' }}</h2>
          <p v-if="source">{{ source.title }}</p>
          <button v-if="query.trim()" type="button" class="rv-button" @click="query = ''">清除搜索</button>
          <button v-else-if="completed && filter !== 'due'" type="button" class="rv-button" @click="restart">开始新一轮</button>
          <button v-else-if="filter !== 'all' || sourceId" type="button" class="rv-button" @click="sourceId = ''; filter = 'all'">查看全部卡片</button>
        </div>
      </div>
    </section>

    <ReviewDashboard v-if="stats" :stats="stats" @records="recordsOpen = true" />
    <aside v-else class="rv-dashboard" aria-label="复习统计"><p v-if="!metaError" class="rv-muted">正在加载统计…</p></aside>

    <ReviewEditor v-if="editor" :card="editor" :save="saveEdit" @close="editor = undefined" />
    <SourceExcerptDialog v-if="excerpt" :source="excerpt" @close="excerpt = undefined" />
    <ElDialog v-model="recordsOpen" title="最近复习记录" width="min(34rem, calc(100vw - 2rem))" append-to-body>
      <ReviewRecords :records="stats?.recent_reviews ?? []" />
    </ElDialog>
  </div>
</template>
