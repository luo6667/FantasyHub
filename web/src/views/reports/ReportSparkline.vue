<script setup lang="ts">
import { computed } from 'vue'
import { useChartColors } from '../../composables/useChartColors'
import { ReportChart, sparklineOption } from './chartOptions'

const props = defineProps<{ values: number[]; label: string; tone?: 'gold' | 'green'; periods?: string[] }>()
const colors = useChartColors()
const chartOption = computed(() => sparklineOption(props.values, colors.value, props.tone === 'green', props.periods))
</script>

<template>
  <div class="report-sparkline" :class="{ 'report-sparkline-empty': !values.length }">
    <ReportChart v-if="values.length" class="report-sparkline-chart" :option="chartOption" :label="label" />
  </div>
</template>
