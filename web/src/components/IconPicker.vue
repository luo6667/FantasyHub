<script setup lang="ts">
import type { Component } from 'vue'

defineProps<{ icons: Record<string, { label: string; component: Component }>; disabled?: boolean }>()
const selected = defineModel<string>({ required: true })
</script>

<template>
  <fieldset class="icon-picker" :disabled="disabled">
    <legend>图标</legend>
    <div class="icon-picker-grid">
      <button v-for="(icon, key) in icons" :key="key" type="button"
        :aria-pressed="selected === key" @click="selected = key">
        <component :is="icon.component" :size="19" aria-hidden="true" />
        {{ icon.label }}
      </button>
    </div>
  </fieldset>
</template>

<style scoped>
.icon-picker { min-width: 0; }
.icon-picker legend { margin-bottom: 0.28rem; }
.icon-picker-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(4.8rem, 1fr)); gap: 0.35rem; }
.icon-picker-grid button {
  display: grid;
  justify-items: center;
  gap: 0.25rem;
  padding: 0.45rem 0.2rem;
  border: 1px solid var(--color-line);
  border-radius: var(--radius-control);
  color: var(--color-muted);
  font-size: 0.72rem;
}
.icon-picker-grid button:hover { background: var(--color-wash); }
.icon-picker-grid button[aria-pressed="true"] {
  color: var(--color-accent-text);
  background: var(--color-accent-soft);
  border-color: var(--color-line);
}
</style>
