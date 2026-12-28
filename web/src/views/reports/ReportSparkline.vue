<script setup lang="ts">
import { computed } from 'vue'
import { useTheme } from '../../composables/useTheme'
import { ReportChart, sparklineOption } from './chartOptions'

const props = defineProps<{ values: number[]; label: string; tone?: 'gold' | 'green'; periodStart?: string }>()
const { theme } = useTheme()
const chartOption = computed(() => sparklineOption(props.values, theme.value, props.tone === 'green', props.periodStart))
</script>

<template>
  <div class="report-sparkline" :class="{ 'report-sparkline-empty': !values.length }">
    <ReportChart v-if="values.length" class="report-sparkline-chart" :option="chartOption" :label="label" />
  </div>
</template>
