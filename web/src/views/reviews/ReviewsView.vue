<script setup lang="ts">
import { ArrowRight, ChevronDown, LibraryBig, Upload } from '@lucide/vue'
import { ElDialog, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/message/style/css'
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { request } from '../../api'
import { apiUrl } from '../../api/config'
import ModelSettings from './ModelSettings.vue'
import ReviewCategoryPicker from './ReviewCategoryPicker.vue'
import ReviewKnowledgePoints from './ReviewKnowledgePoints.vue'
import SourceExcerptDialog from '../../components/SourceExcerptDialog.vue'
import type { EditReviewCard, ReviewCard, ReviewCategory, ReviewRating, ReviewSource } from '../../types/reviews'
import ReviewDashboard from './ReviewDashboard.vue'
import ReviewEditor from './ReviewEditor.vue'
import ReviewFlashcard from './ReviewFlashcard.vue'
import ReviewRecords from './ReviewRecords.vue'
import ReviewSources from './ReviewSources.vue'
import ReviewSummary from './ReviewSummary.vue'
import { errorText, ratings } from './presentation'
import { useReviewSession } from './useReviewSession'
import './reviews.css'

const {
  sources, filteredSources, sourceRevision, totalCards, stats, sourceId, source, currentSource, filter, query, categories, order,
  remaining, current, flipped, completed, loading, busy,
  error, metaError, actionError, notice, refresh, rate, edit, removeCard, move, restart,
} = useReviewSession()

const route = useRoute()
const router = useRouter()
const deletion = shallowRef<ReviewSource>()
const deleting = ref(false)
const deleteError = ref('')
const fileInput = ref<HTMLInputElement>()
const importOpen = ref(false)
const importing = ref(false)
const importError = ref('')
const importCategories = ref<ReviewCategory[]>([])
const categorySource = shallowRef<ReviewSource>()
const categoryDraft = ref<ReviewCategory[]>([])
const savingCategories = ref(false)
const categoryError = ref('')
const pointsId = ref('')
const points = computed(() => sources.value.find((item) => item.doc_id === pointsId.value))
const pointsRevision = ref(0)
watch(() => route.query.action, (action) => { if (action === 'import') openImport() }, { immediate: true })

function openImport() {
  importError.value = ''
  importCategories.value = []
  importOpen.value = true
}

function editCategories(item: ReviewSource) {
  categorySource.value = item
  categoryDraft.value = [...(item.categories ?? [])]
  categoryError.value = ''
}

async function saveCategories() {
  if (!categorySource.value || savingCategories.value) return
  savingCategories.value = true
  categoryError.value = ''
  try {
    await request('setReviewCategories', { id: categorySource.value.doc_id, body: { categories: categoryDraft.value } })
    categorySource.value = undefined
    await refresh()
  } catch (problem) {
    categoryError.value = errorText(problem, '无法保存资料标签')
  } finally {
    savingCategories.value = false
  }
}

async function importFile(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || importing.value) return
  importing.value = true
  importError.value = ''
  try {
    const item = await request('uploadReviewSource', { file, categories: importCategories.value })
    filter.value = 'all'
    categories.value = []
    sourceId.value = item.doc_id
    query.value = ''
    importOpen.value = false
    await refresh()
  } catch (problem) {
    importError.value = errorText(problem, '无法导入资料')
  } finally {
    importing.value = false
  }
}

async function retryImport(id: string) {
  try {
    await request('retryReviewSource', id)
    ElMessage.success('已重新提交生成任务')
    await refresh()
  } catch (problem) {
    ElMessage.error(errorText(problem, '无法重试生成'))
  }
}

function askDelete(item: ReviewSource) {
  deleteError.value = ''
  deletion.value = item
}

async function deleteSource() {
  const item = deletion.value
  if (!item || deleting.value) return
  deleting.value = true
  deleteError.value = ''
  try {
    await request('deleteReviewSource', item.doc_id)
    if (sourceId.value === item.doc_id) sourceId.value = ''
    if (pointsId.value === item.doc_id) pointsId.value = ''
    if (route.query.focus === item.doc_id) {
      const nextQuery = { ...route.query }
      delete nextQuery.focus
      void router.replace({ query: nextQuery })
    }
    deletion.value = undefined
    ElMessage.success('资料已删除')
    await refresh()
  } catch (problem) {
    deleteError.value = errorText(problem, '无法删除复习资料')
  } finally {
    deleting.value = false
  }
}

const pressedRating = ref<ReviewRating>()
const flashcard = ref<InstanceType<typeof ReviewFlashcard>>()
const editor = shallowRef<ReviewCard>()
const excerpt = shallowRef<{ chunk_id: string; doc_title: string; heading_path: string; original: string }>()
const recordsOpen = ref(false)
const summaryOpen = ref(false)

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
  pointsRevision.value++
  ElMessage.success('卡片已更新')
}

async function deleteEditedCard() {
  if (!editor.value) return
  await removeCard(editor.value)
  pointsRevision.value++
  ElMessage.success('卡片已删除')
}

function openExcerpt(card = current.value) {
  if (!card?.chunk_id) return
  const title = sources.value.find((item) => item.doc_id === card.doc_id)?.title ?? '复习资料'
  excerpt.value = {
    chunk_id: card.chunk_id, doc_title: title, heading_path: card.heading_path,
    original: apiUrl('/reviews/sources/' + card.doc_id + '/original'),
  }
}

function shortcuts(event: KeyboardEvent) {
  if (event.repeat || event.isComposing || event.ctrlKey || event.metaKey || event.altKey || event.defaultPrevented ||
      editor.value || excerpt.value || points.value || categorySource.value || deletion.value ||
      importOpen.value || recordsOpen.value || summaryOpen.value || !current.value || busy.value || pressedRating.value) return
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
      v-model:categories="categories"
      :revision="sourceRevision" :focused-id="String(route.query.focus || '')"
      :total="totalCards"
      :selected="sourceId"
      :filter="filter"
      :busy="busy"
      @select="sourceId = $event"
      @filter="filter = $event"
      @import="openImport"
      @categories-edit="editCategories"
      @points="pointsId = $event"
      @retry="retryImport"
      @delete="askDelete"
    />

    <section class="rv-center" aria-labelledby="page-title">
      <header class="rv-center-heading">
        <div><h1 id="page-title">复习卡片</h1><p>根据遗忘曲线安排下一次复习</p></div>
        <div class="rv-heading-actions">
          <ModelSettings />
          <label class="rv-source-select">
            <LibraryBig :size="17" aria-hidden="true" />
            <select v-model="sourceId" aria-label="选择复习来源" :disabled="busy" :title="source?.title">
              <option value="">全部来源 · {{ totalCards }} 张</option>
              <option v-for="item in filteredSources" :key="item.doc_id" :value="item.doc_id">{{ item.title }}</option>
            </select>
            <ChevronDown :size="15" aria-hidden="true" />
          </label>
        </div>
      </header>

      <div class="rv-session">
        <div class="rv-session-progress">
          <span v-if="stats">今天已复习 <strong>{{ stats.today_progress.reviewed_count }}</strong> 张卡片</span>
          <div class="rv-review-order" role="group" aria-label="复习卡片排序">
            <button type="button" :aria-pressed="order === 'normal'" :disabled="busy" @click="order = 'normal'">正常排序</button>
            <button type="button" :aria-pressed="order === 'random'" :disabled="busy" @click="order = 'random'">随机排序</button>
          </div>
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
          <button v-else-if="filter !== 'all' || sourceId || categories.length" type="button" class="rv-button" @click="sourceId = ''; filter = 'all'; categories = []">查看全部卡片</button>
        </div>
      </div>
    </section>

    <ReviewDashboard v-if="stats" :stats="stats" @records="recordsOpen = true" @summary="summaryOpen = true" />
    <aside v-else class="rv-dashboard" aria-label="复习统计"><p v-if="!metaError" class="rv-muted">正在加载统计…</p></aside>

    <ElDialog v-model="importOpen" title="导入复习资料" width="min(30rem, calc(100vw - 2rem))" append-to-body>
      <div class="rv-points">
        <p class="rv-muted">选择 32 MiB 以内的 PDF 或 Markdown。正文会交给当前配置的模型生成复习卡片。</p>
        <ReviewCategoryPicker v-model="importCategories" label="资料标签" :disabled="importing" />
        <input ref="fileInput" hidden type="file" accept=".md,.markdown,.pdf" @change="importFile">
        <button class="rv-button" type="button" :disabled="importing" @click="fileInput?.click()">
          <Upload :size="16" aria-hidden="true" /> {{ importing ? '正在上传…' : '选择文件' }}
        </button>
        <p v-if="importError" class="rv-error" role="alert">{{ importError }}</p>
      </div>
    </ElDialog>
    <ElDialog
      :model-value="Boolean(deletion)"
      title="删除复习资料"
      width="min(30rem, calc(100vw - 2rem))"
      append-to-body
      :show-close="!deleting"
      :close-on-click-modal="!deleting"
      :close-on-press-escape="!deleting"
      @update:model-value="(value) => { if (!value && !deleting) deletion = undefined }"
    >
      <p>删除《{{ deletion?.title }}》后，原文件、对应卡片和复习记录会一并删除。</p>
      <p v-if="deleteError" class="rv-error" role="alert">{{ deleteError }}</p>
      <template #footer>
        <div class="rv-delete-actions">
          <button type="button" class="rv-button" :disabled="deleting" @click="deletion = undefined">取消</button>
          <button type="button" class="rv-button rv-delete-confirm" :disabled="deleting" @click="deleteSource">
            {{ deleting ? '正在删除…' : '删除资料' }}
          </button>
        </div>
      </template>
    </ElDialog>
    <ElDialog
      :model-value="Boolean(categorySource)"
      title="编辑资料标签"
      width="min(30rem, calc(100vw - 2rem))"
      append-to-body
      :show-close="!savingCategories"
      :close-on-click-modal="!savingCategories"
      :close-on-press-escape="!savingCategories"
      @update:model-value="(value) => { if (!value && !savingCategories) categorySource = undefined }"
    >
      <div class="rv-points">
        <p>{{ categorySource?.title }}</p>
        <ReviewCategoryPicker v-model="categoryDraft" label="资料标签" :disabled="savingCategories" />
        <p v-if="categoryError" class="rv-error" role="alert">{{ categoryError }}</p>
        <div class="rv-edit-actions">
          <button type="button" class="rv-button" :disabled="savingCategories" @click="categorySource = undefined">取消</button>
          <button type="button" class="rv-button rv-primary" :disabled="savingCategories" @click="saveCategories">保存标签</button>
        </div>
      </div>
    </ElDialog>
    <ReviewKnowledgePoints v-if="points" :source="points" :revision="pointsRevision"
      @close="pointsId = ''" @edit="editor = $event" @excerpt="openExcerpt" />
    <ReviewEditor v-if="editor" :card="editor" :save="saveEdit" :remove="deleteEditedCard" @close="editor = undefined" />
    <SourceExcerptDialog v-if="excerpt" :source="excerpt" :original="excerpt.original" @close="excerpt = undefined" />
    <ElDialog v-model="recordsOpen" title="最近复习记录" width="min(34rem, calc(100vw - 2rem))" append-to-body>
      <ReviewRecords :records="stats?.recent_reviews ?? []" />
    </ElDialog>
    <ReviewSummary v-if="summaryOpen" :sources="sources" @close="summaryOpen = false" />
  </div>
</template>
