<script setup lang="ts">
import type { SourceType } from '../types/reviews'

defineProps<{ kind: SourceType }>()
</script>

<template>
  <span class="rv-doc-mark" :data-kind="kind" aria-hidden="true">{{ kind === 'pdf' ? 'PDF' : 'M↓' }}</span>
</template>

<style scoped>
.rv-doc-mark {
  display: grid;
  flex: none;
  place-items: center;
  width: 2.15rem;
  height: 2.15rem;
  border-radius: var(--radius-control);
  background: var(--color-wash);
  color: var(--color-ink);
  font-size: 0.68rem;
  font-weight: 700;
}
.rv-doc-mark[data-kind='pdf'] { color: var(--color-accent-text); }
</style>
