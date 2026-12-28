<script setup lang="ts">
import { ElDialog, ElInput } from 'element-plus'
import { ref } from 'vue'
import type { KnowledgeDocument, KnowledgeTag } from '../../types/knowledge'
import { explain } from './presentation'

const props = defineProps<{
  tags: KnowledgeTag[]
  documents: KnowledgeDocument[]
  saveTag: (name: string, id?: string) => Promise<KnowledgeTag>
  removeTag: (id: string) => Promise<void>
}>()
const emit = defineEmits<{ close: [] }>()
const editing = ref<string>()
const deleting = ref<KnowledgeTag>()
const name = ref('')
const error = ref('')
const busy = ref(false)

function edit(tag?: KnowledgeTag) {
  deleting.value = undefined
  editing.value = tag?.id
  name.value = tag?.name ?? ''
  error.value = ''
}

function confirmDelete(tag: KnowledgeTag) {
  edit()
  deleting.value = tag
}

async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    if (deleting.value) await props.removeTag(deleting.value.id)
    else await props.saveTag(name.value, editing.value)
    edit()
  } catch (problem) {
    error.value = explain(problem, '子标签操作失败')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <ElDialog title="管理子标签" :model-value="true" width="min(30rem, calc(100vw - 2rem))" append-to-body
    :show-close="!busy" :close-on-click-modal="!busy" :close-on-press-escape="!busy"
    @update:model-value="open => { if (!open) emit('close') }">
    <ul v-if="tags.length" class="kb-tag-manage-list">
      <li v-for="tag in tags" :key="tag.id">
        <span>{{ tag.name }}</span>
        <button type="button" class="kb-plain" :disabled="busy" :aria-label="`改名 ${tag.name}`" @click="edit(tag)">改名</button>
        <button type="button" class="kb-plain" :disabled="busy" :aria-label="`删除 ${tag.name}`" @click="confirmDelete(tag)">删除</button>
      </li>
    </ul>
    <div v-if="deleting" class="kb-tag-confirm">
      <p>删除「{{ deleting.name }}」将从 {{ documents.filter(doc => doc.tags?.tag_ids.includes(deleting!.id)).length }} 篇文档移除该标签。</p>
      <div class="kb-dialog-actions">
        <button type="button" class="kb-button" :disabled="busy" @click="edit()">取消</button>
        <button type="button" class="kb-button kb-danger" :disabled="busy" @click="submit">确认删除</button>
      </div>
    </div>
    <form v-else class="kb-tag-edit-row" @submit.prevent="submit">
      <ElInput v-model="name" :aria-label="editing ? '新的子标签名称' : '子标签名称'" :placeholder="editing ? '新的子标签名称' : '子标签名称'" :disabled="busy" />
      <button type="submit" class="kb-button kb-primary" :disabled="busy || !name.trim()">{{ editing ? '保存改名' : '新建子标签' }}</button>
      <button v-if="editing" type="button" class="kb-plain" :disabled="busy" @click="edit()">取消</button>
    </form>
    <p v-if="error" class="kb-error" role="alert">{{ error }}</p>
  </ElDialog>
</template>
