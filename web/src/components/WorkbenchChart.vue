<script setup lang="ts">
import { BarChart, GaugeChart, LineChart, PieChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { init, use } from 'echarts/core'
import type { EChartsCoreOption, EChartsType } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

use([BarChart, GaugeChart, LineChart, PieChart, GridComponent, TooltipComponent, CanvasRenderer])

const props = defineProps<{ option: EChartsCoreOption; label: string }>()
const element = ref<HTMLElement>()
let chart: EChartsType | undefined
let resize: ResizeObserver | undefined

onMounted(() => {
  if (!element.value) return
  chart = init(element.value)
  chart.setOption(props.option)
  resize = new ResizeObserver(() => chart?.resize())
  resize.observe(element.value)
})
watch(() => props.option, (option) => chart?.setOption(option, { notMerge: true }))
onBeforeUnmount(() => {
  resize?.disconnect()
  chart?.dispose()
})
</script>

<template>
  <div ref="element" role="img" :aria-label="label" />
</template>
