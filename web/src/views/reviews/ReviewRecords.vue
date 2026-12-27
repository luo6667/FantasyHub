<script setup lang="ts">
import { CircleCheck, CircleX, Contrast } from '@lucide/vue'
import type { ReviewRecord } from '../../types/reviews'
import { ratingLabels, shortTime } from './presentation'

defineProps<{ records: ReviewRecord[] }>()
const icons = { remembered: CircleCheck, vague: Contrast, forgot: CircleX }
</script>

<template>
  <ul v-if="records.length" class="rv-record-list">
    <li v-for="(record, index) in records" :key="record.card_id + record.reviewed_at + index">
      <component :is="icons[record.rating]" class="rv-record-mark" :data-rating="record.rating" :size="18" aria-hidden="true" />
      <div>
        <strong :title="record.question">{{ record.question }}</strong>
        <p><time :datetime="record.reviewed_at">{{ shortTime(record.reviewed_at) }}</time> · {{ ratingLabels[record.rating] }} · {{ record.interval_days }} 天后</p>
      </div>
    </li>
  </ul>
  <p v-else class="rv-muted rv-record-empty">还没有复习记录。</p>
</template>
