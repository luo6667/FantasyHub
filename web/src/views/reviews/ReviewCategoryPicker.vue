<script setup lang="ts">
import type { ReviewCategory } from '../../types/reviews'
import { reviewCategories } from './presentation'

defineProps<{ label: string; disabled?: boolean }>()
const selected = defineModel<ReviewCategory[]>({ required: true })

function toggle(category: ReviewCategory) {
  selected.value = selected.value.includes(category)
    ? selected.value.filter((value) => value !== category)
    : [...selected.value, category]
}
</script>

<template>
  <fieldset class="rv-category-picker" :disabled="disabled">
    <legend>{{ label }}</legend>
    <div>
      <button
        v-for="category in reviewCategories" :key="category.id" type="button"
        :aria-pressed="selected.includes(category.id)" @click="toggle(category.id)"
      >{{ category.label }}</button>
    </div>
  </fieldset>
</template>
