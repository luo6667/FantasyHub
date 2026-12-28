<script setup lang="ts">
import type { Citation } from '../../types/knowledge'
import { inlineText } from './answerText'

defineProps<{ text: string; citations: Citation[]; related?: number }>()
defineEmits<{ cite: [citation: Citation]; highlight: [number: number | undefined] }>()

function findCitation(num: number | undefined, citations: Citation[]) {
  return num === undefined ? undefined : citations.find((citation) => citation.num === num)
}
</script>

<template>
  <template v-for="(part, index) in inlineText(text)" :key="index">
    <button
      v-if="findCitation(part.citation, citations)"
      class="kb-inline-citation"
      :data-related="related !== undefined && related === part.citation"
      @mouseenter="$emit('highlight', part.citation)"
      @mouseleave="$emit('highlight', undefined)"
      @focus="$emit('highlight', part.citation)"
      @blur="$emit('highlight', undefined)"
      type="button"
      :aria-label="`查看引用 ${part.citation}`"
      @click="$emit('cite', findCitation(part.citation, citations)!)"
    >{{ part.text }}</button>
    <strong v-else-if="part.strong">{{ part.text }}</strong>
    <code v-else-if="part.code">{{ part.text }}</code>
    <template v-else>{{ part.text }}</template>
  </template>
</template>
