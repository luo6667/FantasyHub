<script setup lang="ts">
import { Globe, Rss } from '@lucide/vue'
import type { SourceType } from '../types/knowledge'

defineProps<{ kind: SourceType }>()
</script>

<template>
  <span class="kb-doc-mark" :data-kind="kind" aria-hidden="true">
    <Rss v-if="kind === 'rss'" :size="20" />
    <Globe v-else-if="kind === 'web'" :size="20" />
    <template v-else>{{ kind === 'pdf' ? 'PDF' : 'M↓' }}</template>
  </span>
</template>
