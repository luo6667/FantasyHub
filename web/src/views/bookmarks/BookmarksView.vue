<script setup lang="ts">
import ListPager from '../../components/ListPager.vue'
import FilterStrip from '../../components/FilterStrip.vue'
import { vSegment } from '../../composables/segmentRail'
import { ArrowUp, LayoutGrid, List, Plus, Search, Settings2, Tags } from '@lucide/vue'
import { ElDialog, ElInput, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/input/style/css'
import 'element-plus/es/components/message/style/css'
import { computed, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { request } from '../../api'
import { queryText } from '../../router/query'
import BookmarkCategoryManager from './BookmarkCategoryManager.vue'
import BookmarkTagManager from './BookmarkTagManager.vue'
import type { Bookmark, Purpose } from '../../types/bookmarks'
import BookmarkEditor from './BookmarkEditor.vue'
import BookmarkGroupCard from './BookmarkGroupCard.vue'
import { categoryIcon, errorMessage } from './catalog'
import { useBookmarks } from './useBookmarks'
import './bookmarks.css'

const {
  groups, categories, activePurpose, search, visibleGroups, query, page, pages,
  loading, filtering, loadError, filterError, refresh,
} = useBookmarks()

const listLayout = ref(false)
const route = useRoute()
const router = useRouter()
const managingCategories = ref(false)
const editor = shallowRef<{ item?: Bookmark }>()
const deletion = shallowRef<Bookmark>()
const deleting = ref(false)
const deleteError = ref('')
const managingTags = ref(false)
const stats = computed(() => groups.value?.stats)
const showGroupLinks = computed(() => activePurpose.value === 'all' && !query.value)

function edit(item?: Bookmark) {
  editor.value = { item }
}

function showGroup(purpose: Purpose) {
  activePurpose.value = purpose
}

watch(() => route.query.action, (action) => {
  if (route.name !== 'bookmarks' || action !== 'new') return
  edit()
  void router.replace({ query: { ...route.query, action: undefined } })
}, { immediate: true })

async function saved(item: Bookmark, created: boolean) {
  editor.value = undefined
  if (created) search.value = ''
  if (activePurpose.value !== 'all' && activePurpose.value !== item.purpose) {
    activePurpose.value = item.purpose
  }
  ElMessage.success(created ? '链接已收藏' : '收藏已更新')
  await refresh()
}

function confirmDelete(item: Bookmark) {
  deleteError.value = ''
  deletion.value = item
}

async function remove() {
  if (!deletion.value || deleting.value) return
  deleting.value = true
  deleteError.value = ''
  try {
    await request('deleteBookmark', deletion.value.id)
    deletion.value = undefined
    ElMessage.success('收藏已删除')
    await refresh()
  } catch (error) {
    deleteError.value = errorMessage(error, '删除收藏失败，请重试。')
  } finally {
    deleting.value = false
  }
}


</script>

<template>
  <section class="bookmark-page" aria-labelledby="page-title">
    <header class="bookmark-hero">
      <div>
        <p class="bookmark-breadcrumb">首页 <span>/</span> 收藏夹</p>
        <div class="bookmark-title-line">
          <h1 id="page-title"><span class="text-secondary">我的</span>收藏夹</h1>
          <span v-if="stats" class="bookmark-total">共 {{ stats.total }} 项 · {{ stats.group_count }} 个分类</span>
        </div>
        <p class="bookmark-intro">按目的整理你收藏的项目、资讯与工具，<br class="desktop-break" />让每条收藏都随时可查、随时可用。</p>
      </div>

      <dl v-if="stats" class="bookmark-stats">
        <div><dt>个分类</dt><dd>{{ stats.group_count }}</dd></div>
        <div><dt>项目收藏</dt><dd>{{ stats.total }}</dd></div>
        <div>
          <dt>本周新增</dt>
          <dd>{{ stats.week_new }} <ArrowUp v-if="stats.week_new" :size="20" aria-hidden="true" /></dd>
        </div>
      </dl>
    </header>

    <div class="bookmark-toolbar">
      <FilterStrip>
      <div v-segment class="purpose-filter" role="group" aria-label="分类筛选">
        <button type="button" :aria-pressed="activePurpose === 'all'" @click="activePurpose = 'all'">
          全部 <span v-if="stats">{{ stats.total }}</span>
        </button>
        <button
          v-for="category in categories"
          :key="category.purpose"
          type="button"
          :aria-pressed="activePurpose === category.purpose"
          @click="activePurpose = category.purpose"
        >
          <component :is="categoryIcon(category.icon)" :size="16" aria-hidden="true" />
          {{ category.name }}
          <span v-if="stats">{{ category.count }}</span>
        </button>
      </div>
      </FilterStrip>

      <div class="bookmark-toolbar-actions">
        <ElInput
          v-model="search"
          aria-label="在收藏中筛选"
          placeholder="在收藏中筛选…"
          clearable
          class="bookmark-search"
        >
          <template #prefix><Search :size="17" aria-hidden="true" /></template>
        </ElInput>

        <button
          type="button"
          class="bookmark-control layout-switch"
          aria-label="列表布局"
          :aria-pressed="listLayout"
          :title="listLayout ? '切换为网格布局' : '切换为列表布局'"
          @click="listLayout = !listLayout"
        >
          <component :is="listLayout ? List : LayoutGrid" :size="17" aria-hidden="true" />
        </button>

        <button class="bookmark-control" type="button" :disabled="!groups" @click="managingCategories = true">
          <Settings2 :size="16" aria-hidden="true" /> 管理分类
        </button>
        <button class="bookmark-control" type="button" @click="managingTags = true">
          <Tags :size="16" aria-hidden="true" /> 管理标签
        </button>
        <button class="bookmark-primary" type="button" @click="edit()">
          <Plus :size="16" aria-hidden="true" /> 新增收藏
        </button>
      </div>
    </div>

    <div v-if="loadError || filterError" class="bookmark-notice" role="alert">
      <span>{{ loadError || filterError }}</span>
      <button class="bookmark-control" type="button" @click="refresh">重试</button>
    </div>

    <div v-if="(loading && !groups) || (filtering && !visibleGroups.length)" class="bookmark-loading loading-placeholder" role="status">
      正在加载收藏…
    </div>
    <div v-else-if="!visibleGroups.length && !loadError && !filterError" class="bookmark-empty">
      <h2>{{ query ? '没有找到匹配的收藏' : activePurpose === 'all' ? '暂无收藏' : '这个分类还没有收藏' }}</h2>
      <button v-if="query" type="button" class="bookmark-control" @click="search = ''">清除筛选</button>
      <button v-else type="button" class="bookmark-primary" @click="edit()">新增收藏</button>
    </div>
    <div v-else-if="visibleGroups.length" class="bookmark-grid" :class="{ 'is-list': listLayout }" :aria-busy="filtering">
      <BookmarkGroupCard
        v-for="group in visibleGroups"
        :key="group.purpose"
        :group="group"
        :show-all="showGroupLinks"
        :focused-id="queryText(route.query.focus)"
        @select="showGroup"
        @edit="edit"
        @remove="confirmDelete"
      />
    </div>

    <ListPager v-if="activePurpose !== 'all' || query" v-model="page" :pages="pages" label="收藏分页" />
    <BookmarkCategoryManager
      v-if="managingCategories"
      :categories="categories"
      @close="managingCategories = false"
      :refresh="refresh"
    />

    <BookmarkTagManager v-if="managingTags" :refresh="refresh" @close="managingTags = false" />

    <BookmarkEditor
      v-if="editor"
      :item="editor.item"
      :categories="categories"
      @close="editor = undefined"
      @saved="saved"
    />

    <ElDialog
      v-if="deletion"
      :model-value="true"
      title="删除收藏"
      width="min(28rem, calc(100vw - 2rem))"
      :close-on-click-modal="!deleting"
      :close-on-press-escape="!deleting"
      :show-close="!deleting"
      append-to-body
      @update:model-value="(open) => { if (!open) deletion = undefined }"
    >
      <p>确定删除「{{ deletion.title }}」？</p>
      <p v-if="deleteError" class="bookmark-form-error" role="alert">{{ deleteError }}</p>
      <template #footer>
        <div class="bookmark-form-actions">
          <button class="bookmark-control" type="button" :disabled="deleting" @click="deletion = undefined">取消</button>
          <button class="bookmark-primary bookmark-danger" type="button" :disabled="deleting" @click="remove">
            {{ deleting ? '正在删除…' : '删除收藏' }}
          </button>
        </div>
      </template>
    </ElDialog>
  </section>
</template>
