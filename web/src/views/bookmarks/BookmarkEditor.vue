<script setup lang="ts">
import { ElDialog, ElInput } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/input/style/css'
import { computed, ref } from 'vue'
import ListPager from '../../components/ListPager.vue'
import { useServerPage } from '../../composables/useServerPage'
import { request } from '../../api'
import type { Bookmark, BookmarkCategory } from '../../types/bookmarks'
import { asWebUrl, errorMessage } from './catalog'

const props = defineProps<{ item?: Bookmark; categories: BookmarkCategory[] }>()
const emit = defineEmits<{ close: []; saved: [item: Bookmark, created: boolean] }>()

const link = ref(props.item?.url ?? '')
const title = ref(props.item?.title ?? '')
const purpose = ref(props.item?.purpose ?? '')
const tags = ref(props.item?.tags ?? [])
const filterTags = ref('')
const newTag = ref('')
const creatingTag = ref(false)
const tagError = ref('')
const { rows: catalog, page: tagPage, pages: tagPages, loading: loadingTags, error: catalogError, reload: loadTags } = useServerPage(
  (params, signal) => request('bookmarkTagPage', params, { signal }), { query: () => filterTags.value, size: 24 },
)
const choices = computed(() => [...new Set([...tags.value, ...catalog.value.map(({ name }) => name)])])

function toggleTag(name: string) {
  tags.value = tags.value.includes(name) ? tags.value.filter((tag) => tag !== name) : [...tags.value, name]
}

async function addTag() {
  const name = newTag.value.trim()
  if (!name || creatingTag.value) return
  creatingTag.value = true
  tagError.value = ''
  try {
    if (!choices.value.includes(name)) await request('saveBookmarkTag', { name })
    if (!tags.value.includes(name)) tags.value = [...tags.value, name]
    void loadTags()
    newTag.value = ''
  } catch (problem) {
    tagError.value = errorMessage(problem, '新建标签失败')
  } finally {
    creatingTag.value = false
  }
}
const saving = ref(false)
const error = ref('')

async function save() {
  if (saving.value || creatingTag.value) return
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

  if (!props.categories.some((category) => category.purpose === purpose.value)) {
    error.value = '请选择分类。'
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
          tags: tags.value,
        },
      })
      emit('saved', updated, false)
    } else if (url) {
      const item = await request('createBookmark', { url: url.href, title: itemTitle || undefined, purpose: purpose.value, tags: tags.value })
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
        <label for="bookmark-purpose">分类</label>
        <select id="bookmark-purpose" v-model="purpose" class="bookmark-field-control" :disabled="saving" required>
          <option value="" disabled>请选择分类</option>
          <option v-for="category in categories" :key="category.purpose" :value="category.purpose">{{ category.name }}</option>
        </select>
      </div>
      <fieldset class="bookmark-field" :disabled="saving || creatingTag">
        <legend>标签（选填）</legend>
        <ElInput v-model="filterTags" aria-label="搜索已有标签" placeholder="搜索已有标签…" clearable />
        <div v-if="choices.length" class="bookmark-tag-picker">
          <button v-for="name in choices" :key="name" type="button" class="bookmark-control"
            :aria-pressed="tags.includes(name)" @click="toggleTag(name)">{{ name }}</button>
        </div>
        <p v-if="loadingTags" role="status">正在加载标签…</p>
        <div v-else-if="catalogError" class="bookmark-form-error" role="alert">
          {{ errorMessage(catalogError, '标签加载失败') }} <button type="button" class="bookmark-control" @click="loadTags">重试</button>
        </div>
        <ListPager v-model="tagPage" :pages="tagPages" label="可选标签分页" />
        <p v-if="tagError" class="bookmark-form-error" role="alert">{{ tagError }}</p>
        <div class="bookmark-tag-add">
          <ElInput v-model="newTag" aria-label="新标签名称" placeholder="新标签名称" maxlength="80" @keydown.enter.prevent="addTag" />
          <button type="button" class="bookmark-control" :disabled="!newTag.trim()" @click="addTag">添加标签</button>
        </div>
      </fieldset>
      <p v-if="error" class="bookmark-form-error" role="alert">{{ error }}</p>
      <div class="bookmark-form-actions">
        <button type="button" class="bookmark-control" :disabled="saving" @click="emit('close')">取消</button>
        <button type="submit" class="bookmark-primary" :disabled="saving || creatingTag">{{ saving ? '正在保存…' : '保存收藏' }}</button>
      </div>
    </form>
  </ElDialog>
</template>
