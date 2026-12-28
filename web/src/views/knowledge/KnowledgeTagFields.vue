<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { ElInput } from 'element-plus'
import { ref } from 'vue'
import { knowledgeCategories, type DocumentTags, type KnowledgeTag } from '../../types/knowledge'
import { explain } from './presentation'

const props = defineProps<{
  tags: KnowledgeTag[]
  disabled: boolean
  createTag: (name: string) => Promise<KnowledgeTag>
}>()
const model = defineModel<DocumentTags>({ required: true })
const creating = defineModel<boolean>('creating', { required: true })
const showInput = ref(false)
const name = ref('')
const error = ref('')

function toggle<K extends keyof DocumentTags>(field: K, id: DocumentTags[K][number]) {
  const values: readonly DocumentTags[K][number][] = model.value[field]
  model.value = {
    ...model.value,
    [field]: values.includes(id) ? values.filter(value => value !== id) : [...values, id],
  }
}

async function add() {
  if (!name.value.trim() || props.disabled || creating.value) return
  creating.value = true
  error.value = ''
  try {
    const tag = await props.createTag(name.value)
    toggle('tag_ids', tag.id)
    name.value = ''
    showInput.value = false
  } catch (problem) {
    error.value = explain(problem, '新建子标签失败')
  } finally {
    creating.value = false
  }
}
</script>

<template>
  <fieldset class="kb-tag-fields" :disabled="disabled || creating">
    <legend>总标签（必选，可多选）</legend>
    <div class="kb-pills">
      <button v-for="(label, id) in knowledgeCategories" :key="id" type="button"
        :aria-pressed="model.category_ids.includes(id)" @click="toggle('category_ids', id)">{{ label }}</button>
    </div>
  </fieldset>
  <fieldset class="kb-tag-fields" :disabled="disabled || creating">
    <legend>子标签（选填）</legend>
    <div class="kb-pills">
      <button v-for="tag in tags" :key="tag.id" type="button"
        :aria-pressed="model.tag_ids.includes(tag.id)" @click="toggle('tag_ids', tag.id)">{{ tag.name }}</button>
      <button v-if="!showInput" type="button" class="kb-tag-add" @click="showInput = true"><Plus :size="13" /> 新建子标签</button>
    </div>
    <div v-if="showInput" class="kb-tag-edit-row">
      <ElInput v-model="name" aria-label="子标签名称" :disabled="disabled || creating" @keydown.enter.prevent="add" />
      <button type="button" class="kb-button" :disabled="!name.trim()" @click="add">添加</button>
      <button type="button" class="kb-plain" @click="showInput = false; error = ''; name = ''">取消</button>
    </div>
    <p v-if="error" class="kb-error" role="alert">{{ error }}</p>
  </fieldset>
</template>
