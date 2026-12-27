<script setup lang="ts">
import { computed } from 'vue'
import { ReportChart, sparklineOption } from './chartOptions'

const props = defineProps<{ values: number[]; label: string; tone?: 'gold' | 'green' }>()
const chartOption = computed(() => sparklineOption(props.values, props.tone === 'green' ? '#6d8a46' : undefined))
</script>

<template>
  <div class="report-sparkline" :class="{ 'report-sparkline-empty': !values.length }">
    <ReportChart v-if="values.length" class="report-sparkline-chart" :option="chartOption" :label="label" />
  </div>
</template>
