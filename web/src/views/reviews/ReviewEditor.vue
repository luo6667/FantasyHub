<script setup lang="ts">
import { Plus, Trash2 } from '@lucide/vue'
import { ElDialog, ElInput } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/input/style/css'
import { ref } from 'vue'
import type { EditReviewCard, ReviewCard } from '../../types/reviews'
import { errorText } from './presentation'

const props = defineProps<{ card: ReviewCard; save: (changes: EditReviewCard) => Promise<void>; remove: () => Promise<void> }>()
const emit = defineEmits<{ close: [] }>()
const question = ref(props.card.question)
const answer = ref(props.card.answer)
const tags = ref(props.card.tags.map((name, id) => ({ id, name })))
let nextTagId = tags.value.length
const newTag = ref('')
const saving = ref(false)
const confirmingDelete = ref(false)
const deleting = ref(false)
const error = ref('')

function addTag() {
  const name = newTag.value.trim()
  if (!name || saving.value) return
  tags.value.push({ id: nextTagId++, name })
  newTag.value = ''
}

async function confirmDelete() {
  if (deleting.value) return
  error.value = ''
  deleting.value = true
  try {
    await props.remove()
    emit('close')
  } catch (problem) {
    error.value = errorText(problem, '无法删除复习卡片')
  } finally {
    deleting.value = false
  }
}

function onTagEnter(event: Event, isNew = false) {
  if (event instanceof KeyboardEvent && event.isComposing) return
  event.preventDefault()
  if (isNew) addTag()
}

async function submit() {
  if (saving.value) return
  if (!question.value.trim() || !answer.value.trim()) {
    error.value = '问题和参考答案都需要填写。'
    return
  }
  addTag()
  const names = tags.value.map(({ name }) => name.trim()).filter(Boolean)
  const tagsChanged = names.length !== props.card.tags.length ||
    names.some((name, index) => name !== props.card.tags[index])
  error.value = ''
  saving.value = true
  try {
    await props.save({
      question: question.value.trim(), answer: answer.value.trim(),
      ...(tagsChanged ? { tags: names } : {}),
    })
    emit('close')
  } catch (problem) {
    error.value = errorText(problem, '保存卡片失败')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <ElDialog
    :model-value="true"
    title="编辑卡片"
    width="min(32rem, calc(100vw - 2rem))"
    :show-close="!saving && !deleting"
    :close-on-click-modal="!saving && !deleting"
    :close-on-press-escape="!saving && !deleting"
    append-to-body
    @update:model-value="(open) => { if (!open) emit('close') }"
  >
    <div v-if="confirmingDelete" class="rv-edit">
      <p>删除这张卡片后，它的复习记录也会一并删除。</p>
      <p v-if="error" class="rv-error" role="alert">{{ error }}</p>
      <div class="rv-edit-actions">
        <button type="button" class="rv-button" :disabled="deleting" @click="confirmingDelete = false; error = ''">返回编辑</button>
        <button type="button" class="rv-button rv-delete-confirm" :disabled="deleting" @click="confirmDelete">
          {{ deleting ? '正在删除…' : '确认删除卡片' }}
        </button>
      </div>
    </div>
    <form v-else class="rv-edit" novalidate @submit.prevent="submit">
      <label for="rv-edit-question">问题</label>
      <ElInput id="rv-edit-question" v-model="question" type="textarea" :rows="3" :disabled="saving" />
      <label for="rv-edit-answer">参考答案</label>
      <ElInput id="rv-edit-answer" v-model="answer" type="textarea" :rows="4" :disabled="saving" />
      <fieldset class="rv-edit-tags" :disabled="saving">
        <legend>主题标签</legend>
        <div v-for="(tag, index) in tags" :key="tag.id" class="rv-edit-tag-row">
          <ElInput v-model="tag.name" :aria-label="'编辑主题标签 ' + (index + 1)"
            :disabled="saving" @keydown.enter="onTagEnter($event)" />
          <button type="button" class="rv-button" :aria-label="tag.name ? '删除标签 ' + tag.name : '删除空标签'"
            @click="tags.splice(index, 1)">
            <Trash2 :size="15" aria-hidden="true" />
          </button>
        </div>
        <div class="rv-edit-tag-row">
          <ElInput v-model="newTag" aria-label="新主题标签" placeholder="输入标签名称"
            :disabled="saving" @keydown.enter="onTagEnter($event, true)" />
          <button type="button" class="rv-button" :disabled="!newTag.trim()" @click="addTag">
            <Plus :size="15" aria-hidden="true" /> 添加
          </button>
        </div>
      </fieldset>
      <p v-if="error" class="rv-error" role="alert">{{ error }}</p>
      <div class="rv-edit-actions">
        <button type="button" class="rv-button rv-delete-confirm rv-edit-delete" :disabled="saving"
          @click="confirmingDelete = true; error = ''">删除卡片</button>
        <button type="button" class="rv-button" :disabled="saving" @click="emit('close')">取消</button>
        <button type="submit" class="rv-button rv-primary" :disabled="saving">{{ saving ? '正在保存…' : '保存卡片' }}</button>
      </div>
    </form>
  </ElDialog>
</template>
