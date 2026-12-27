<script setup lang="ts">
import { Ellipsis, FileText, Plus, Rss, Search } from '@lucide/vue'
import { ElDialog, ElDropdown, ElDropdownItem, ElDropdownMenu, ElInput, ElMessage } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/dropdown/style/css'
import 'element-plus/es/components/dropdown-item/style/css'
import 'element-plus/es/components/dropdown-menu/style/css'
import 'element-plus/es/components/input/style/css'
import 'element-plus/es/components/message/style/css'
import { computed, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { request } from '../../api'
import { queryText } from '../../router/query'
import type { KnowledgeDocument, SourceType } from '../../types/knowledge'
import DocumentMark from '../../components/DocumentMark.vue'
import KnowledgeImport from './KnowledgeImport.vue'
import { documentMeta, documentStatus, explain, sourceNames, sourceTypes } from './presentation'

const props = defineProps<{
  documents: KnowledgeDocument[]
  selected: string[]
  loading: boolean
  error: string
}>()
const emit = defineEmits<{ toggle: [id: string]; refresh: [] }>()
const route = useRoute()
const query = ref(queryText(route.query.q))
const type = ref<SourceType | 'all'>('all')
const importKind = ref<SourceType>()
const deletion = shallowRef<KnowledgeDocument>()
const working = ref('')
const deleteError = ref('')

watch(() => [route.query.q, route.query.focus], () => {
  type.value = 'all'
  query.value = queryText(route.query.q)
})

const visible = computed(() => {
  const term = query.value.trim().toLowerCase()
  return props.documents.filter((item) => (type.value === 'all' || item.source_type === type.value) &&
    (!term || [item.title, item.source_url].some((value) => value.toLowerCase().includes(term))))
})
const indexed = computed(() => props.documents.filter((item) => item.status === 'ready').length)
const progress = computed(() => props.documents.length ? Math.round(indexed.value / props.documents.length * 100) : 0)

function imported(title: string) {
  importKind.value = undefined
  query.value = ''
  type.value = 'all'
  ElMessage.success(`已提交「${title}」的索引任务`)
  emit('refresh')
}

async function documentAction(command: string, item: KnowledgeDocument) {
  if (working.value) return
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
    await request('deleteDocument', deletion.value.id)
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
  <aside class="kb-sources" aria-labelledby="kb-sources-title">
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
          <component :is="kind === 'rss' ? Rss : FileText" :size="14" aria-hidden="true" />
          {{ kind === 'rss' ? 'RSS 订阅' : sourceNames[kind] }}
        </button>
      </div>
    </div>

    <div class="kb-documents">
      <div class="kb-document-heading">
        <h3>文档列表</h3><span>{{ selected.length ? `已选 ${selected.length} 篇` : '全部索引文档' }}</span>
      </div>
      <div v-if="error" class="kb-error" role="alert">
        {{ error }} <button type="button" class="kb-plain" @click="emit('refresh')">重试</button>
      </div>
      <p v-else-if="loading && !documents.length" class="kb-muted" role="status">正在加载文档…</p>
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

    <KnowledgeImport v-if="importKind" :initial="importKind" @close="importKind = undefined" @imported="imported" />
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
