import type { EChartsCoreOption } from 'echarts/core'
import { defineAsyncComponent } from 'vue'
import { compactCount } from './presentation'

export const ReportChart = defineAsyncComponent(() => import('../../components/WorkbenchChart.vue'))

export function sparklineOption(values: number[], color = '#bc7328'): EChartsCoreOption {
  return {
    animation: false,
    grid: { top: 3, left: 1, right: 1, bottom: 0 },
    xAxis: { type: 'category', data: values.map((_, index) => String(index)), boundaryGap: false, show: false },
    yAxis: { type: 'value', scale: true, show: false },
    series: [{
      type: 'line',
      data: values,
      smooth: 0.25,
      showSymbol: false,
      lineStyle: { width: 1.35, color },
      areaStyle: {
        color: {
          type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
          colorStops: [{ offset: 0, color: color + '55' }, { offset: 1, color: color + '0b' }],
        },
      },
    }],
  }
}

export function keywordOption(rows: { keyword: string; count: number }[]): EChartsCoreOption {
  return {
    animation: false,
    grid: { left: 83, right: 49, top: 4, bottom: 4 },
    xAxis: { type: 'value', show: false },
    yAxis: {
      type: 'category',
      inverse: true,
      data: rows.map(({ keyword }) => keyword),
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { interval: 0, color: '#5b4731', fontSize: 11, width: 75, overflow: 'truncate' },
    },
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' }, valueFormatter: (value: number) => compactCount(value) },
    series: [{
      type: 'bar',
      data: rows.map(({ count }) => count),
      barMaxWidth: 8,
      itemStyle: {
        borderRadius: [2, 6, 6, 2],
        color: { type: 'linear', x: 0, y: 0, x2: 1, y2: 0, colorStops: [
          { offset: 0, color: '#bb5c1b' }, { offset: 0.67, color: '#d78c48' }, { offset: 1, color: '#eac28e' },
        ] },
      },
      label: {
        show: true, position: 'right', color: '#352518', fontSize: 11,
        formatter: ({ value }: { value: number }) => compactCount(value),
      },
    }],
  }
}
