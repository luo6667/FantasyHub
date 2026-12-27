<script setup lang="ts">
import { computed } from 'vue'
import type { Citation } from '../../types/knowledge'
import AnswerInline from './AnswerInline.vue'
import { answerBlocks } from './answerText'

const props = defineProps<{ content: string; citations: Citation[] }>()
const emit = defineEmits<{ cite: [citation: Citation] }>()
const blocks = computed(() => answerBlocks(props.content))
</script>

<template>
  <div class="kb-answer-content">
    <template v-for="(block, index) in blocks" :key="index">
      <div v-if="block.kind === 'table'" class="kb-table-wrap" tabindex="0" aria-label="回答中的表格">
        <table>
          <thead><tr><th v-for="(column, cell) in block.header" :key="cell" scope="col">{{ column }}</th></tr></thead>
          <tbody>
            <tr v-for="(row, rowIndex) in block.rows" :key="rowIndex">
              <td v-for="(value, cell) in row" :key="cell">
                <AnswerInline :text="value" :citations="citations" @cite="emit('cite', $event)" />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <component v-else-if="block.kind === 'list'" :is="block.ordered ? 'ol' : 'ul'">
        <li v-for="(row, rowIndex) in block.rows" :key="rowIndex">
          <AnswerInline :text="row" :citations="citations" @cite="emit('cite', $event)" />
        </li>
      </component>
      <pre v-else-if="block.kind === 'code'"><code>{{ block.text }}</code></pre>
      <component v-else :is="block.kind === 'heading' ? 'h3' : block.kind === 'quote' ? 'blockquote' : 'p'">
        <AnswerInline :text="block.text" :citations="citations" @cite="emit('cite', $event)" />
      </component>
    </template>
  </div>
</template>
