<script setup lang="ts">
defineProps<{ pages: number; label: string }>()
const page = defineModel<number>({ required: true })
</script>

<template>
  <nav v-if="pages > 1" class="list-pager" :aria-label="label">
    <button type="button" :disabled="page <= 1" @click="page--">上一页</button>
    <span aria-live="polite">{{ page }} / {{ pages }}</span>
    <button type="button" :disabled="page >= pages" @click="page++">下一页</button>
  </nav>
</template>

<style scoped>
.list-pager { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 0.5rem; padding: 0.55rem 0.25rem; color: var(--color-muted); font-size: 0.78rem; }
.list-pager button { padding: 0.25rem 0.5rem; border-radius: var(--radius-control); background: var(--color-wash); color: var(--color-ink); }
.list-pager button:disabled { opacity: 0.45; }
</style>
