<script setup lang="ts">
import type { Citation } from '../../types/knowledge'
import { inlineText } from './answerText'

defineProps<{ text: string; citations: Citation[] }>()
defineEmits<{ cite: [citation: Citation] }>()

function findCitation(num: number | undefined, citations: Citation[]) {
  return num === undefined ? undefined : citations.find((citation) => citation.num === num)
}
</script>

<template>
  <template v-for="(part, index) in inlineText(text)" :key="index">
    <button
      v-if="findCitation(part.citation, citations)"
      class="kb-inline-citation"
      type="button"
      :aria-label="`查看引用 ${part.citation}`"
      @click="$emit('cite', findCitation(part.citation, citations)!)"
    >{{ part.text }}</button>
    <strong v-else-if="part.strong">{{ part.text }}</strong>
    <code v-else-if="part.code">{{ part.text }}</code>
    <template v-else>{{ part.text }}</template>
  </template>
</template>
