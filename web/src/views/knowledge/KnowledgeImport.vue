<script setup lang="ts">
import { FileUp, Rss } from '@lucide/vue'
import { ElDialog, ElInput } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/input/style/css'
import { computed, ref, shallowRef } from 'vue'
import { request } from '../../api'
import type { DocumentTags, KnowledgeTag, SourceType } from '../../types/knowledge'
import KnowledgeTagFields from './KnowledgeTagFields.vue'
import { explain, isWebUrl } from './presentation'

const props = defineProps<{
  initial: SourceType
  initialFile?: File
  tags?: KnowledgeTag[]
  createTag?: (name: string) => Promise<KnowledgeTag>
}>()
const emit = defineEmits<{ close: []; imported: [title: string] }>()
const importTypes = [
  { value: 'web', label: '网页链接' },
  { value: 'file', label: '本地文档' },
  { value: 'rss', label: 'RSS' },
] as const
type ImportType = (typeof importTypes)[number]['value']
const kind = ref<ImportType>(props.initial === 'web' || props.initial === 'rss' ? props.initial : 'file')
const file = shallowRef(props.initialFile)
const url = ref('')
const title = ref('')
const busy = ref(false)
const creatingTag = ref(false)
const classification = ref<DocumentTags>({ category_ids: [], tag_ids: [] })
const error = ref('')
const linkImport = computed(() => kind.value === 'rss' || kind.value === 'web')

function select(type: ImportType) {
  kind.value = type
  error.value = ''
}

function pick(event: Event) {
  file.value = (event.target as HTMLInputElement).files?.[0]
  error.value = ''
}

async function submit() {
  if (busy.value || creatingTag.value) return
  error.value = ''
  if (linkImport.value ? !isWebUrl(url.value.trim()) : !file.value?.size) {
    error.value = linkImport.value ? '请输入有效的 HTTP 或 HTTPS 链接。' : '请选择非空的文档。'
    return
  }

  if (kind.value === 'file' && file.value && !/\.(md|markdown|pdf)$/i.test(file.value.name)) {
    error.value = '请选择 Markdown 或 PDF 文件。'
    return
  }
  const tags = props.createTag ? classification.value : undefined
  if (tags && !tags.category_ids.length) {
    error.value = '请选择至少一个总标签。'
    return
  }

  busy.value = true
  try {
    if (kind.value === 'web') {
      const document = await request('addWeb', { url: url.value.trim(), title: title.value.trim() || undefined, tags })
      emit('imported', document.title)
      return
    }
    const result = kind.value === 'rss'
      ? await request('addRss', { feed_url: url.value.trim(), title: title.value.trim() || undefined, tags })
      : await request('uploadDocument', tags ? { file: file.value!, tags } : file.value!)
    emit('imported', result.title)
  } catch (problem) {
    error.value = explain(problem, '提交导入失败')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <ElDialog
    title="导入文档"
    :model-value="true"
    width="min(32rem, calc(100vw - 2rem))"
    :show-close="!busy && !creatingTag"
    :close-on-click-modal="!busy && !creatingTag"
    :close-on-press-escape="!busy && !creatingTag"
    append-to-body
    @update:model-value="(open) => { if (!open) emit('close') }"
  >
    <form class="kb-form" novalidate @submit.prevent="submit">
      <div class="kb-pills" role="group" aria-label="导入类型">
        <button v-for="type in importTypes" :key="type.value" type="button" :aria-pressed="type.value === kind" :disabled="busy" @click="select(type.value)">
          {{ type.label }}
        </button>
      </div>
      <template v-if="linkImport">
        <label for="kb-feed-url">{{ kind === 'web' ? '文章链接' : 'RSS 订阅链接' }}</label>
        <ElInput id="kb-feed-url" v-model="url" type="url" @input="error = ''" placeholder="https://" :disabled="busy" />
        <label for="kb-feed-title">{{ kind === 'web' ? '文章标题（选填）' : '订阅名称（选填）' }}</label>
        <ElInput id="kb-feed-title" v-model="title" :disabled="busy" />
      </template>
      <label v-else :key="kind" class="kb-upload-field">
        <FileUp :size="23" aria-hidden="true" />
        <span>{{ file?.name || '选择 Markdown 或 PDF 文件' }}</span>
        <input id="kb-import-file" type="file" accept=".md,.markdown,.pdf,text/markdown,application/pdf" :disabled="busy" @change="pick" />
      </label>
      <KnowledgeTagFields v-if="tags && createTag" v-model="classification" v-model:creating="creatingTag"
        :tags="tags" :create-tag="createTag" :disabled="busy" />
      <p v-if="error" class="kb-error" role="alert">{{ error }}</p>
      <div class="kb-dialog-actions">
        <button type="button" class="kb-button" :disabled="busy || creatingTag" @click="emit('close')">取消</button>
        <button type="submit" class="kb-button kb-primary" :disabled="busy || creatingTag">
          <Rss v-if="kind === 'rss'" :size="14" aria-hidden="true" />
          {{ busy ? '正在提交…' : kind === 'rss' ? '添加订阅' : '导入并索引' }}
        </button>
      </div>
    </form>
  </ElDialog>
</template>
