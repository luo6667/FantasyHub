<script setup lang="ts">
import { ArrowDown, ArrowUp, Pencil, Plus, Trash2 } from '@lucide/vue'
import { ElDialog } from 'element-plus'
import { computed, ref } from 'vue'
import { request } from '../../api'
import IconPicker from '../../components/IconPicker.vue'
import type { BookmarkCategory, BookmarkCategoryInput, BookmarkGroups } from '../../types/bookmarks'
import { categoryIcon, categoryIcons, errorMessage } from './catalog'

type Group = BookmarkGroups['groups'][number]
const props = defineProps<{ categories: Group[]; refresh: () => Promise<void> }>()
const emit = defineEmits<{ close: [] }>()
const draft = ref<(BookmarkCategoryInput & { purpose?: string })>()
const deleting = ref<Group>()
const target = ref('')
const busy = ref(false)
const error = ref('')
const destinations = computed(() => props.categories.filter(({ purpose }) => purpose !== deleting.value?.purpose))

function edit(category?: BookmarkCategory) {
  error.value = ''
  draft.value = category ? { purpose: category.purpose, name: category.name, icon: category.icon } : { name: '', icon: 'folder' }
}

function selectDelete(category: Group) {
  error.value = ''
  target.value = ''
  deleting.value = category
}

async function change(operation: () => Promise<unknown>) {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try {
    await operation()
    draft.value = undefined
    deleting.value = undefined
    await props.refresh()
  } catch (problem) {
    error.value = errorMessage(problem, '操作失败，请重试。')
  } finally {
    busy.value = false
  }
}

function save() {
  if (!draft.value) return
  const { purpose, name, icon } = draft.value
  return change(() => purpose
    ? request('updateBookmarkCategory', { purpose, name, icon })
    : request('createBookmarkCategory', { name, icon }))
}

function move(index: number, direction: -1 | 1) {
  const order = props.categories.map(({ purpose }) => purpose)
  const next = index + direction
  if (next < 0 || next >= order.length) return
  const [purpose] = order.splice(index, 1)
  order.splice(next, 0, purpose!)
  return change(() => request('orderBookmarkCategories', { order }))
}

function remove() {
  const category = deleting.value
  if (!category || (category.count > 0 && !target.value)) return
  return change(() => request('deleteBookmarkCategory', { purpose: category.purpose, target: target.value || undefined }))
}

function back() {
  draft.value = undefined
  deleting.value = undefined
  error.value = ''
}
</script>

<template>
  <ElDialog
    :model-value="true"
    :title="draft ? (draft.purpose ? '编辑分类' : '新增分类') : deleting ? '删除分类' : '管理分类'"
    width="min(34rem, calc(100vw - 2rem))"
    :close-on-click-modal="!busy"
    :close-on-press-escape="!busy"
    :show-close="!busy"
    append-to-body
    @update:model-value="(open) => { if (!open) emit('close') }"
  >
    <form v-if="draft" class="bookmark-form" @submit.prevent="save">
      <div class="bookmark-field">
        <label for="category-name">分类名称</label>
        <input id="category-name" v-model="draft.name" class="bookmark-field-control" maxlength="40" required :disabled="busy" />
      </div>
      <IconPicker v-model="draft.icon" :icons="categoryIcons" :disabled="busy" />
      <p v-if="error" class="bookmark-form-error" role="alert">{{ error }}</p>
      <div class="bookmark-form-actions">
        <button type="button" class="bookmark-control" :disabled="busy" @click="back">取消</button>
        <button type="submit" class="bookmark-primary" :disabled="busy || !draft.name.trim()">保存分类</button>
      </div>
    </form>

    <form v-else-if="deleting" class="bookmark-form" @submit.prevent="remove">
      <p v-if="deleting.count">「{{ deleting.name }}」中有 {{ deleting.count }} 项收藏。请选择要迁入的分类。</p>
      <p v-else>确定删除空分类「{{ deleting.name }}」？</p>
      <div v-if="deleting.count" class="bookmark-field">
        <label for="category-target">迁入分类</label>
        <select id="category-target" v-model="target" class="bookmark-field-control" :disabled="busy" required>
          <option value="" disabled>请选择分类</option>
          <option v-for="category in destinations" :key="category.purpose" :value="category.purpose">{{ category.name }}</option>
        </select>
      </div>
      <p v-if="error" class="bookmark-form-error" role="alert">{{ error }}</p>
      <div class="bookmark-form-actions">
        <button type="button" class="bookmark-control" :disabled="busy" @click="back">取消</button>
        <button type="submit" class="bookmark-primary bookmark-danger" :disabled="busy || (deleting.count > 0 && !target)">
          {{ deleting.count ? '迁移并删除' : '删除分类' }}
        </button>
      </div>
    </form>

    <div v-else class="bookmark-form" :aria-busy="busy">
      <ol class="category-management-list">
        <li v-for="(category, index) in categories" :key="category.purpose" class="category-management-row">
          <component :is="categoryIcon(category.icon)" :size="19" aria-hidden="true" />
          <span class="category-management-name">{{ category.name }}</span>
          <span class="category-management-count">{{ category.count }} 项</span>
          <div class="category-management-actions">
            <button type="button" class="bookmark-control" :aria-label="`上移${category.name}`" title="上移" :disabled="busy || index === 0" @click="move(index, -1)"><ArrowUp :size="15" /></button>
            <button type="button" class="bookmark-control" :aria-label="`下移${category.name}`" title="下移" :disabled="busy || index === categories.length - 1" @click="move(index, 1)"><ArrowDown :size="15" /></button>
            <button type="button" class="bookmark-control" :aria-label="`编辑${category.name}`" title="编辑分类" :disabled="busy" @click="edit(category)"><Pencil :size="15" /></button>
            <button type="button" class="bookmark-control" :aria-label="`删除${category.name}`" :title="categories.length < 2 ? '至少保留一个分类' : '删除分类'" :disabled="busy || categories.length < 2" @click="selectDelete(category)"><Trash2 :size="15" /></button>
          </div>
        </li>
      </ol>
      <p v-if="error" class="bookmark-form-error" role="alert">{{ error }}</p>
      <div class="bookmark-form-actions">
        <button type="button" class="bookmark-primary" :disabled="busy" @click="edit()"><Plus :size="16" aria-hidden="true" />新增分类</button>
      </div>
    </div>
  </ElDialog>
</template>
