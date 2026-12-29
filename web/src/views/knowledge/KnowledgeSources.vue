<script setup lang="ts">
import { Binary, BookOpen, Bot, Check, ChevronDown, CodeXml, Database, Ellipsis, FileText, Folder, Globe, LayoutPanelTop, Plus, Rss, Search, Server, Tags } from '@lucide/vue'
import { ElDialog, ElDropdown, ElDropdownItem, ElDropdownMenu, ElInput, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/dropdown/style/css'
import 'element-plus/es/components/dropdown-item/style/css'
import 'element-plus/es/components/dropdown-menu/style/css'
import 'element-plus/es/components/input/style/css'
import 'element-plus/es/components/message/style/css'
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { request } from '../../api'
import { useMock } from '../../api/config'
import { queryText } from '../../router/query'
import { knowledgeCategories, type DocumentTags, type KnowledgeCategory, type KnowledgeDocument, type KnowledgeTag, type SourceType } from '../../types/knowledge'
import DocumentMark from '../../components/DocumentMark.vue'
import KnowledgeImport from './KnowledgeImport.vue'
import KnowledgeTagFields from './KnowledgeTagFields.vue'
import KnowledgeTagManager from './KnowledgeTagManager.vue'
import { documentMeta, documentStatus, explain, sourceNames, sourceTypes } from './presentation'

const props = defineProps<{
  documents: KnowledgeDocument[]
  selected: string[]
  loading: boolean
  error: string
}>()
const emit = defineEmits<{ toggle: [id: string]; selectMany: [ids: string[], checked: boolean]; refresh: [] }>()
const route = useRoute()
const router = useRouter()
const query = ref(queryText(route.query.q))
const type = ref<SourceType | 'all'>('all')
const category = ref<KnowledgeCategory | 'all'>('all')
const categoryIcons = {
  frontend: LayoutPanelTop,
  backend: Server,
  database: Database,
  ai_agent: Bot,
  algorithms: Binary,
  handcoding: CodeXml,
}
const categoryLabel = computed(() => category.value === 'all' ? '全部文档' : knowledgeCategories[category.value])
const importKind = ref<SourceType>()
const droppedFile = shallowRef<File>()
const dropDepth = ref(0)
function enterDrop(event: DragEvent) {
  if (!event.dataTransfer?.types.includes('Files')) return
  event.preventDefault()
  dropDepth.value += 1
}
function hoverDrop(event: DragEvent) {
  if (!event.dataTransfer?.types.includes('Files')) return
  event.preventDefault()
  event.dataTransfer.dropEffect = 'copy'
}
function leaveDrop() { dropDepth.value = Math.max(0, dropDepth.value - 1) }
function dropDocument(event: DragEvent) {
  if (!event.dataTransfer?.types.includes('Files')) return
  event.preventDefault()
  dropDepth.value = 0
  const file = event.dataTransfer.files[0]
  if (importKind.value || !file) return
  const kind = /\.pdf$/i.test(file.name) ? 'pdf' : /\.(md|markdown)$/i.test(file.name) ? 'markdown' : undefined
  if (!kind) { ElMessage.warning('请选择 PDF 或 Markdown 文档。'); return }
  droppedFile.value = file
  importKind.value = kind
}
watch(importKind, (kind) => { if (!kind) droppedFile.value = undefined })
const deletion = shallowRef<KnowledgeDocument>()
const working = ref('')
const deleteError = ref('')
const tags = shallowRef<KnowledgeTag[]>([])
const managingTags = ref(false)
const editing = shallowRef<KnowledgeDocument>()
const tagDraft = ref<DocumentTags>({ category_ids: [], tag_ids: [] })
const creatingTag = ref(false)
const savingTags = ref(false)
const tagError = ref('')

onMounted(async () => {
  if (!useMock) return
  const { listKnowledgeTags } = await import('../../mocks/knowledge-tags')
  tags.value = listKnowledgeTags()
})

watch(() => [route.query.q, route.query.focus], () => {
  type.value = 'all'
  category.value = 'all'
  query.value = queryText(route.query.q)
})

const visible = computed(() => {
  const term = query.value.trim().toLowerCase()
  return props.documents.filter((item) => (type.value === 'all' || item.source_type === type.value) &&
    (category.value === 'all' || item.tags?.category_ids.includes(category.value)) &&
    (!term || [item.title, item.source_url].some((value) => value.toLowerCase().includes(term))))
})
const indexed = computed(() => props.documents.filter((item) => item.status === 'ready').length)
const progress = computed(() => props.documents.length ? Math.round(indexed.value / props.documents.length * 100) : 0)
const selectableIds = computed(() => visible.value.filter(doc => doc.status === 'ready').map(doc => doc.id))
const allVisibleSelected = computed(() => selectableIds.value.length > 0 && selectableIds.value.every(id => props.selected.includes(id)))
const categoryCounts = computed(() => {
  const counts = new Map<KnowledgeCategory, number>()
  for (const doc of props.documents) {
    for (const id of doc.tags?.category_ids ?? []) counts.set(id, (counts.get(id) ?? 0) + 1)
  }
  return counts
})
const tagNames = computed(() => new Map(tags.value.map(tag => [tag.id, tag.name])))

function chooseCategory(command: KnowledgeCategory | 'all' | 'manage') {
  if (command === 'manage') managingTags.value = true
  else category.value = command
}

async function saveTag(name: string, id?: string) {
  const { saveKnowledgeTag } = await import('../../mocks/knowledge-tags')
  const saved = saveKnowledgeTag(name, id)
  tags.value = id ? tags.value.map(tag => tag.id === id ? saved : tag) : [...tags.value, saved]
  return saved
}

async function removeTag(id: string) {
  const { deleteKnowledgeTag } = await import('../../mocks/knowledge-tags')
  tags.value = deleteKnowledgeTag(id)
  emit('refresh')
}

async function saveDocumentTags() {
  if (!editing.value || savingTags.value || creatingTag.value) return
  tagError.value = ''
  if (!tagDraft.value.category_ids.length) {
    tagError.value = '请选择至少一个总标签。'
    return
  }
  savingTags.value = true
  try {
    const { updateDocumentTags } = await import('../../mocks/knowledge-tags')
    updateDocumentTags(editing.value.id, tagDraft.value)
    editing.value = undefined
    emit('refresh')
    ElMessage.success('标签已保存')
  } catch (problem) {
    tagError.value = explain(problem, '标签保存失败')
  } finally {
    savingTags.value = false
  }
}

watch(() => route.query.action, (action) => {
  if (route.name !== 'knowledge' || action !== 'import') return
  importKind.value = 'markdown'
  void router.replace({ query: { ...route.query, action: undefined } })
}, { immediate: true })

function imported(title: string) {
  importKind.value = undefined
  query.value = ''
  type.value = 'all'
  category.value = 'all'
  ElMessage.success(`已提交「${title}」的索引任务`)
  emit('refresh')
}

async function documentAction(command: string, item: KnowledgeDocument) {
  if (working.value) return
  if (useMock && command === 'tags') {
    tagDraft.value = {
      category_ids: [...(item.tags?.category_ids ?? [])],
      tag_ids: [...(item.tags?.tag_ids ?? [])],
    }
    tagError.value = ''
    editing.value = item
    return
  }
  if (command === 'delete') {
    deleteError.value = ''
    deletion.value = item
    return
  }
  if (command !== 'reindex') return
  working.value = item.id
  try {
    await request('reindexDocument', item.id)
    ElMessage.success('已提交重新索引')
    emit('refresh')
  } catch (error) {
    ElMessage.error(explain(error, '重新索引失败'))
  } finally {
    working.value = ''
  }
}

async function remove() {
  if (!deletion.value || working.value) return
  working.value = deletion.value.id
  deleteError.value = ''
  try {
    const id = deletion.value.id
    await request('deleteDocument', id)
    if (useMock && props.selected.includes(id)) emit('toggle', id)
    deletion.value = undefined
    ElMessage.success('文档已删除')
    emit('refresh')
  } catch (error) {
    deleteError.value = explain(error, '删除文档失败')
  } finally {
    working.value = ''
  }
}
</script>

<template>
  <aside class="kb-sources" aria-labelledby="kb-sources-title" @dragenter="enterDrop" @dragover="hoverDrop" @dragleave="leaveDrop" @drop="dropDocument">
    <div v-if="dropDepth" class="kb-drop-overlay" aria-hidden="true">松开鼠标以导入 PDF 或 Markdown</div>
    <div class="kb-sources-controls">
      <div class="kb-section-heading">
        <h2 id="kb-sources-title">知识来源</h2>
        <span class="kb-count">{{ documents.length }} 篇</span>
      </div>
      <p class="kb-muted">已导入文档将用于问答检索</p>
      <ElInput v-model="query" placeholder="搜索已导入文档…" aria-label="搜索知识来源" clearable class="kb-doc-search">
        <template #prefix><Search :size="17" aria-hidden="true" /></template>
      </ElInput>
      <div class="kb-pills" role="group" aria-label="文档类型筛选">
        <button type="button" :aria-pressed="type === 'all'" @click="type = 'all'">全部</button>
        <button v-for="filter in sourceTypes" :key="filter" type="button" :aria-pressed="type === filter" @click="type = filter">
          {{ sourceNames[filter] }}
        </button>
      </div>

      <button type="button" class="kb-button kb-primary kb-import" @click="importKind = 'markdown'">
        <Plus :size="17" aria-hidden="true" /> 导入文档
      </button>
      <div class="kb-import-types" role="group" aria-label="快速导入">
        <button v-for="kind in sourceTypes" :key="kind" type="button" class="kb-plain" @click="importKind = kind">
          <component :is="kind === 'web' ? Globe : kind === 'rss' ? Rss : FileText" :size="14" aria-hidden="true" />
          {{ kind === 'web' ? '网页链接' : kind === 'rss' ? 'RSS 订阅' : sourceNames[kind] }}
        </button>
      </div>
    </div>

    <div class="kb-documents">
      <div class="kb-document-heading">
        <h3>文档列表</h3>
        <ElDropdown v-if="useMock" trigger="click" placement="bottom-end" popper-class="kb-category-popper"
          :show-arrow="false" :offset="6" @command="chooseCategory">
          <button class="kb-button kb-category-trigger" type="button" :aria-label="`按总标签筛选，当前为${categoryLabel}`">
            <Folder :size="15" aria-hidden="true" />
            {{ categoryLabel }}
            <ChevronDown class="kb-category-chevron" :size="13" aria-hidden="true" />
          </button>
          <template #dropdown>
            <ElDropdownMenu class="kb-category-menu">
              <ElDropdownItem command="all" :aria-current="category === 'all' || undefined">
                <BookOpen class="kb-category-icon" :size="15" aria-hidden="true" />
                <span class="kb-category-label">全部文档</span>
                <span class="kb-category-count">{{ documents.length }}</span>
                <Check v-if="category === 'all'" class="kb-category-check" :size="14" aria-hidden="true" />
              </ElDropdownItem>
              <ElDropdownItem v-for="(label, id) in knowledgeCategories" :key="id" :command="id" :aria-current="category === id || undefined">
                <component :is="categoryIcons[id]" class="kb-category-icon" :size="15" aria-hidden="true" />
                <span class="kb-category-label">{{ label }}</span>
                <span class="kb-category-count">{{ categoryCounts.get(id) ?? 0 }}</span>
                <Check v-if="category === id" class="kb-category-check" :size="14" aria-hidden="true" />
              </ElDropdownItem>
              <ElDropdownItem command="manage" class="kb-category-manage" divided>
                <Tags class="kb-category-icon" :size="15" aria-hidden="true" />
                <span class="kb-category-label">管理子标签</span>
              </ElDropdownItem>
            </ElDropdownMenu>
          </template>
        </ElDropdown>
        <span v-else>{{ selected.length ? `已选 ${selected.length} 篇` : '全部索引文档' }}</span>
      </div>
      <div v-if="useMock" class="kb-list-selection">
        <span aria-live="polite">{{ selected.length ? `已选 ${selected.length} 篇` : '全部索引文档' }}</span>
        <button type="button" class="kb-plain" :disabled="!selectableIds.length"
          @click="emit('selectMany', selectableIds, !allVisibleSelected)">
          {{ allVisibleSelected ? '取消勾选当前列表' : '一键勾选当前列表' }}
        </button>
      </div>
      <div v-if="error" class="kb-error" role="alert">
        {{ error }} <button type="button" class="kb-plain" @click="emit('refresh')">重试</button>
      </div>
      <p v-else-if="loading && !documents.length" class="kb-muted loading-placeholder" role="status">正在加载文档…</p>
      <p v-else-if="!visible.length" class="kb-muted kb-doc-empty">{{ documents.length ? '没有匹配的文档' : '导入文档后即可提问' }}</p>
      <ul v-if="visible.length">
        <li v-for="document in visible" :key="document.id" class="kb-doc" :data-selected="selected.includes(document.id)" :data-result="document.id === queryText(route.query.focus) || undefined">
          <label class="kb-doc-main">
            <DocumentMark :kind="document.source_type" />
            <span class="kb-doc-information">
              <strong :title="document.title">{{ document.title }}</strong>
              <span>{{ documentMeta(document) }}</span>
              <small class="kb-doc-status" :data-status="document.status" :title="document.error_msg || undefined">
                {{ documentStatus(document) }}
              </small>
              <span v-if="useMock && document.tags" class="kb-doc-tags">
                <span v-for="id in document.tags.category_ids" :key="id" class="kb-doc-category">{{ knowledgeCategories[id] }}</span>
                <template v-for="id in document.tags.tag_ids" :key="id">
                  <span v-if="tagNames.has(id)">{{ tagNames.get(id) }}</span>
                </template>
              </span>
            </span>
            <input
              type="checkbox"
              :checked="selected.includes(document.id)"
              :disabled="document.status !== 'ready' && !selected.includes(document.id)"
              :aria-label="`引用 ${document.title}`"
              @change="emit('toggle', document.id)"
            />
          </label>
          <ElDropdown trigger="click" @command="(command) => documentAction(command, document)">
            <button class="kb-icon kb-doc-menu" type="button" :aria-label="`操作 ${document.title}`" :disabled="working === document.id">
              <Ellipsis :size="16" aria-hidden="true" />
            </button>
            <template #dropdown>
              <ElDropdownMenu>
                <ElDropdownItem v-if="useMock" command="tags">编辑标签</ElDropdownItem>
                <ElDropdownItem command="reindex" :disabled="!['ready', 'failed'].includes(document.status)">重新索引</ElDropdownItem>
                <ElDropdownItem command="delete" divided>删除文档</ElDropdownItem>
              </ElDropdownMenu>
            </template>
          </ElDropdown>
        </li>
      </ul>
    </div>

    <div v-if="documents.length" class="kb-index-overview">
      <div><strong>索引概览</strong><span>{{ indexed }} / {{ documents.length }} 篇</span></div>
      <progress :value="progress" max="100" aria-label="文档索引完成比例">{{ progress }}%</progress>
    </div>

    <KnowledgeImport v-if="importKind" :initial="importKind" :initial-file="droppedFile" :tags="useMock ? tags : undefined"
      :create-tag="useMock ? saveTag : undefined" @close="importKind = undefined" @imported="imported" />
    <KnowledgeTagManager v-if="managingTags" :tags="tags" :documents="documents" :save-tag="saveTag" :remove-tag="removeTag"
      @close="managingTags = false" />
    <ElDialog v-if="editing" title="编辑标签" :model-value="true" width="min(30rem, calc(100vw - 2rem))"
      append-to-body :show-close="!savingTags && !creatingTag" :close-on-click-modal="!savingTags && !creatingTag"
      :close-on-press-escape="!savingTags && !creatingTag" @update:model-value="open => { if (!open) editing = undefined }">
      <form class="kb-form" @submit.prevent="saveDocumentTags">
        <p>{{ editing.title }}</p>
        <KnowledgeTagFields v-model="tagDraft" v-model:creating="creatingTag" :tags="tags" :create-tag="saveTag" :disabled="savingTags" />
        <p v-if="tagError" class="kb-error" role="alert">{{ tagError }}</p>
        <div class="kb-dialog-actions">
          <button type="button" class="kb-button" :disabled="savingTags || creatingTag" @click="editing = undefined">取消</button>
          <button type="submit" class="kb-button kb-primary" :disabled="savingTags || creatingTag">保存标签</button>
        </div>
      </form>
    </ElDialog>
    <ElDialog
      v-if="deletion"
      title="删除文档"
      :model-value="true"
      width="min(28rem, calc(100vw - 2rem))"
      :show-close="!working"
      :close-on-click-modal="!working"
      :close-on-press-escape="!working"
      append-to-body
      @update:model-value="(open) => { if (!open) deletion = undefined }"
    >
      <p>删除「{{ deletion.title }}」及其索引和复习卡片？</p>
      <p v-if="deleteError" class="kb-error" role="alert">{{ deleteError }}</p>
      <template #footer>
        <div class="kb-dialog-actions">
          <button type="button" class="kb-button" :disabled="Boolean(working)" @click="deletion = undefined">取消</button>
          <button type="button" class="kb-button kb-danger" :disabled="Boolean(working)" @click="remove">{{ working ? '删除中…' : '删除文档' }}</button>
        </div>
      </template>
    </ElDialog>
  </aside>
</template>
