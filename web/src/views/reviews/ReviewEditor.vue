<script setup lang="ts">
import { ElDialog, ElInput } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/input/style/css'
import { ref } from 'vue'
import type { EditReviewCard, ReviewCard } from '../../types/reviews'
import { errorText } from './presentation'

const props = defineProps<{ card: ReviewCard; save: (changes: EditReviewCard) => Promise<void> }>()
const emit = defineEmits<{ close: [] }>()
const question = ref(props.card.question)
const answer = ref(props.card.answer)
const saving = ref(false)
const error = ref('')

async function submit() {
  if (saving.value) return
  if (!question.value.trim() || !answer.value.trim()) {
    error.value = '问题和参考答案都需要填写。'
    return
  }
  error.value = ''
  saving.value = true
  try {
    await props.save({ question: question.value.trim(), answer: answer.value.trim() })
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
    :show-close="!saving"
    :close-on-click-modal="!saving"
    :close-on-press-escape="!saving"
    append-to-body
    @update:model-value="(open) => { if (!open) emit('close') }"
  >
    <form class="rv-edit" novalidate @submit.prevent="submit">
      <label for="rv-edit-question">问题</label>
      <ElInput id="rv-edit-question" v-model="question" type="textarea" :rows="3" :disabled="saving" />
      <label for="rv-edit-answer">参考答案</label>
      <ElInput id="rv-edit-answer" v-model="answer" type="textarea" :rows="4" :disabled="saving" />
      <p v-if="error" class="rv-error" role="alert">{{ error }}</p>
      <div class="rv-edit-actions">
        <button type="button" class="rv-button" :disabled="saving" @click="emit('close')">取消</button>
        <button type="submit" class="rv-button rv-primary" :disabled="saving">{{ saving ? '正在保存…' : '保存卡片' }}</button>
      </div>
    </form>
  </ElDialog>
</template>
