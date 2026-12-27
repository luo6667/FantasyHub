<script setup lang="ts">
import { Rss } from '@lucide/vue'
import type { SourceType } from '../types/knowledge'

defineProps<{ kind: SourceType }>()
</script>

<template>
  <span class="kb-doc-mark" :data-kind="kind" aria-hidden="true">
    <Rss v-if="kind === 'rss'" :size="20" />
    <template v-else>{{ kind === 'pdf' ? 'PDF' : 'M↓' }}</template>
  </span>
</template>
