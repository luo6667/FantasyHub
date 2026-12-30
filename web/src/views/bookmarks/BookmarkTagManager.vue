<script setup lang="ts">
import ListPager from '../../components/ListPager.vue'
import { useServerPage } from '../../composables/useServerPage'
import { Pencil, Trash2 } from '@lucide/vue'
import { ElDialog, ElInput } from 'element-plus'
import { ref } from 'vue'
import { request } from '../../api'
import type { BookmarkTag } from '../../types/bookmarks'
import { errorMessage } from './catalog'

const props = defineProps<{ refresh: () => Promise<void> }>()
const emit = defineEmits<{ close: [] }>()
const query = ref('')
const editing = ref<string>()
const deleting = ref<BookmarkTag>()
const name = ref('')
const actionError = ref('')
const busy = ref(false)
const { rows: visible, page, pages: pageCount, loading, error, reload: load } = useServerPage(
  (params, signal) => request('bookmarkTagPage', params, { signal }), { query: () => query.value },
)

function edit(tag?: BookmarkTag) {
  editing.value = tag?.name
  deleting.value = undefined
  name.value = tag?.name ?? ''
  actionError.value = ''
}

function confirmDelete(tag: BookmarkTag) {
  edit()
  deleting.value = tag
}

async function submit() {
  if (busy.value) return
  busy.value = true
  actionError.value = ''
  try {
    if (deleting.value) await request('deleteBookmarkTag', deleting.value.name)
    else await request('saveBookmarkTag', { name: name.value, previous: editing.value })
    edit()
    await Promise.all([load(), props.refresh()])
  } catch (problem) {
    actionError.value = errorMessage(problem, '标签操作失败')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <ElDialog title="管理收藏标签" :model-value="true" width="min(32rem, calc(100vw - 2rem))" append-to-body
    :show-close="!busy" :close-on-click-modal="!busy" :close-on-press-escape="!busy"
    @update:model-value="open => { if (!open) emit('close') }">
    <div class="bookmark-form">
      <ElInput v-model="query" aria-label="搜索收藏标签" placeholder="搜索收藏标签…" clearable />
      <p v-if="loading" role="status">正在加载标签…</p>
      <ul v-else-if="visible.length" class="category-management-list bookmark-tag-list">
        <li v-for="tag in visible" :key="tag.name" class="category-management-row">
          <span class="category-management-name">{{ tag.name }}</span>
          <span class="category-management-count">{{ tag.count }} 项</span>
          <div class="category-management-actions">
            <button type="button" class="bookmark-control" :aria-label="`改名 ${tag.name}`" title="改名" :disabled="busy" @click="edit(tag)"><Pencil :size="15" /></button>
            <button type="button" class="bookmark-control" :aria-label="`删除 ${tag.name}`" title="删除标签" :disabled="busy" @click="confirmDelete(tag)"><Trash2 :size="15" /></button>
          </div>
        </li>
      </ul>
      <p v-else-if="!error">暂无标签</p>
      <ListPager v-model="page" :pages="pageCount" label="收藏标签分页" />
      <form v-if="deleting" class="bookmark-form" @submit.prevent="submit">
        <p>删除「{{ deleting.name }}」将从 {{ deleting.count }} 项收藏中移除该标签。</p>
        <div class="bookmark-form-actions">
          <button type="button" class="bookmark-control" :disabled="busy" @click="edit()">取消</button>
          <button type="submit" class="bookmark-primary bookmark-danger" :disabled="busy">删除标签</button>
        </div>
      </form>
      <form v-else class="bookmark-form" @submit.prevent="submit">
        <div class="bookmark-field">
          <label for="bookmark-tag-name">{{ editing ? '新名称' : '标签名称' }}</label>
          <ElInput id="bookmark-tag-name" v-model="name" maxlength="80" :disabled="busy" />
        </div>
        <div class="bookmark-form-actions">
          <button v-if="editing" type="button" class="bookmark-control" :disabled="busy" @click="edit()">取消</button>
          <button type="submit" class="bookmark-primary" :disabled="busy || !name.trim()">{{ editing ? '保存改名' : '新建标签' }}</button>
        </div>
      </form>
      <p v-if="error || actionError" class="bookmark-form-error" role="alert">{{ actionError || errorMessage(error, '标签加载失败') }}</p>
    </div>
  </ElDialog>
</template>
