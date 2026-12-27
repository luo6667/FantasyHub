<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'
import { RouterLink } from 'vue-router'
import { useMock } from '../../api/config'
import type { Citation, ConversationSnapshot } from '../../types/knowledge'
import KnowledgeAnswer from './KnowledgeAnswer.vue'
import SourceExcerptDialog from '../../components/SourceExcerptDialog.vue'

const props = defineProps<{ token: string }>()
const data = shallowRef<ConversationSnapshot>()
const citation = shallowRef<Citation>()
const loading = ref(true)

onMounted(async () => {
  try {
    if (useMock) {
      const { readMockShare } = await import('../../mocks/shares')
      data.value = readMockShare(props.token)
    }
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <section class="kb-shared" aria-labelledby="kb-shared-title">
    <header>
      <div>
        <span class="kb-muted">只读分享</span>
        <h1 id="kb-shared-title">{{ data?.title || '分享对话' }}</h1>
      </div>
      <RouterLink class="kb-button" to="/knowledge">返回知识库</RouterLink>
    </header>
    <p v-if="loading" class="kb-muted" role="status">正在加载分享…</p>
    <p v-else-if="!data" class="kb-panel kb-shared-empty">
      {{ useMock ? '找不到分享快照。请在生成链接的浏览器中打开。' : '请使用后端返回的可访问只读链接。' }}
    </p>
    <template v-for="message in data?.messages" :key="message.id">
      <article v-if="message.role === 'user'" class="kb-question" aria-label="提问"><p>{{ message.content }}</p></article>
      <KnowledgeAnswer v-else :message="message" readonly @cite="citation = $event" />
    </template>
    <SourceExcerptDialog v-if="citation" :source="citation" snapshot @close="citation = undefined" />
  </section>
</template>
