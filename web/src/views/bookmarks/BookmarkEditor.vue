<script setup lang="ts">
import { ElDialog, ElInput } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/input/style/css'
import { ref } from 'vue'
import { request } from '../../api'
import { purposes } from '../../types/bookmarks'
import type { Bookmark, Purpose } from '../../types/bookmarks'
import { asWebUrl, errorMessage, purposeInfo } from './catalog'

const props = defineProps<{ item?: Bookmark; initialPurpose: Purpose }>()
const emit = defineEmits<{ close: []; saved: [item: Bookmark, created: boolean] }>()

const link = ref(props.item?.url ?? '')
const title = ref(props.item?.title ?? '')
const purpose = ref(props.item?.purpose ?? props.initialPurpose)
const tags = ref(props.item?.tags.join('，') ?? '')
const saving = ref(false)
const error = ref('')

async function save() {
  if (saving.value) return
  error.value = ''
  const url = asWebUrl(link.value.trim())
  if (!props.item && !url) {
    error.value = '请输入有效的 HTTP 或 HTTPS 链接。'
    return
  }
  if (props.item && !title.value.trim()) {
    error.value = '请输入收藏标题。'
    return
  }

  const itemTitle = title.value.trim()
  saving.value = true
  try {
    if (props.item) {
      const updated = await request('editBookmark', {
        id: props.item.id,
        body: {
          title: itemTitle,
          purpose: purpose.value,
          tags: [...new Set(tags.value.split(/[,，、]/).map((tag) => tag.trim()).filter(Boolean))],
        },
      })
      emit('saved', updated, false)
    } else if (url) {
      const item = await request('createBookmark', { url: url.href, title: itemTitle || undefined, purpose: purpose.value })
      emit('saved', item, true)
    }
  } catch (problem) {
    error.value = errorMessage(problem, '保存收藏失败，请重试。')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <ElDialog
    :model-value="true"
    :title="item ? '编辑收藏' : '新增收藏'"
    width="min(31rem, calc(100vw - 2rem))"
    :close-on-click-modal="!saving"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    append-to-body
    @update:model-value="(open) => { if (!open) emit('close') }"
  >
    <form class="bookmark-form" novalidate @submit.prevent="save">
      <div class="bookmark-field">
        <label for="bookmark-url">链接</label>
        <ElInput
          id="bookmark-url"
          v-model="link"
          type="url"
          placeholder="https://"
          :readonly="Boolean(item)"
          :disabled="saving"
          :aria-required="!item"
        />
      </div>
      <div class="bookmark-field">
        <label for="bookmark-title">{{ item ? '标题' : '标题（选填）' }}</label>
        <ElInput id="bookmark-title" v-model="title" :disabled="saving" :aria-required="Boolean(item)" />
      </div>
      <div class="bookmark-field">
        <label for="bookmark-purpose">用途</label>
        <select id="bookmark-purpose" v-model="purpose" class="bookmark-field-control" :disabled="saving">
          <option v-for="value in purposes" :key="value" :value="value">{{ purposeInfo[value].label }}</option>
        </select>
      </div>
      <div v-if="item" class="bookmark-field">
        <label for="bookmark-tags">标签</label>
        <ElInput id="bookmark-tags" v-model="tags" placeholder="用逗号分隔标签" :disabled="saving" />
      </div>
      <p v-if="error" class="bookmark-form-error" role="alert">{{ error }}</p>
      <div class="bookmark-form-actions">
        <button type="button" class="bookmark-control" :disabled="saving" @click="emit('close')">取消</button>
        <button type="submit" class="bookmark-primary" :disabled="saving">{{ saving ? '正在保存…' : '保存收藏' }}</button>
      </div>
    </form>
  </ElDialog>
</template>
