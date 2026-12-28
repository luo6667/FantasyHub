import type { EChartsCoreOption } from 'echarts/core'
import { defineAsyncComponent } from 'vue'
import ChartLoading from '../../components/ChartLoading.vue'
import { compactCount } from './presentation'

export const ReportChart = defineAsyncComponent({ loader: () => import('../../components/WorkbenchChart.vue'), loadingComponent: ChartLoading })

export function sparklineOption(values: number[], theme: 'light' | 'dark', green = false, periodStart?: string): EChartsCoreOption {
  const colors = chartColors(theme)
  const color = green ? colors.success : colors.accent
  const start = periodStart ? Date.parse(periodStart + 'T00:00:00Z') : Number.NaN
  const labels = values.map((_, index) => Number.isFinite(start)
    ? new Date(start + index * 86_400_000).toISOString().slice(0, 10)
    : '第 ' + (index + 1) + ' 个数据点')
  return {
    animation: false,
    grid: { top: 3, left: 1, right: 1, bottom: 0 },
    tooltip: { trigger: 'axis', appendToBody: true, backgroundColor: colors.paper, borderColor: colors.line,
      textStyle: { color: colors.ink, fontSize: 11 }, axisPointer: { type: 'line', lineStyle: { color: colors.muted } } },
    xAxis: { type: 'category', data: labels, boundaryGap: false, show: false },
    yAxis: { type: 'value', scale: true, show: false },
    series: [{
      name: '趋势', type: 'line',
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

function chartColors(theme: 'light' | 'dark') {
  return theme === 'dark'
    ? { paper: '#161617', line: '#4c4b51', ink: '#f4f4f2', muted: '#aaa9ad', accent: '#ff865c', success: '#83d8a5' }
    : { paper: '#ffffff', line: '#c9c5bd', ink: '#191816', muted: '#68655f', accent: '#a74724', success: '#246746' }
}

export function keywordOption(rows: { keyword: string; count: number }[], theme: 'light' | 'dark'): EChartsCoreOption {
  const colors = chartColors(theme)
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
      axisLabel: { interval: 0, color: colors.muted, fontSize: 11, width: 75, overflow: 'truncate' },
    },
    tooltip: { backgroundColor: colors.paper, borderColor: colors.line, textStyle: { color: colors.ink }, trigger: 'axis', axisPointer: { type: 'shadow' }, valueFormatter: (value: number) => compactCount(value) },
    series: [{
      type: 'bar',
      data: rows.map(({ count }) => count),
      barMaxWidth: 8,
      itemStyle: {
        borderRadius: [2, 6, 6, 2],
        color: colors.accent,
      },
      label: {
        show: true, position: 'right', color: colors.ink, fontSize: 11,
        formatter: ({ value }: { value: number }) => compactCount(value),
      },
    }],
  }
}
