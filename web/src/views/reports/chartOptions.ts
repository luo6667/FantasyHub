import type { EChartsCoreOption } from 'echarts/core'
import { chartTooltip, trendTooltip, type ChartColors } from '../../composables/useChartColors'
import { compactCount } from './presentation'

export { AsyncChart as ReportChart } from '../../components/asyncChart'

export function sparklineOption(values: number[], colors: ChartColors, green = false, periods: string[] = []): EChartsCoreOption {
  const color = green ? colors.trendSuccess : colors.accent
  // The API returns weekly totals, with gaps possible when an issue was skipped.
  const labels = values.map((_, index) => {
    if (periods.length === values.length) return periods[index]
    if (index === values.length - 1 && periods.length) return periods[periods.length - 1]
    return '第 ' + (index + 1) + ' 个数据点'
  })
  return {
    animation: false,
    grid: { top: 3, left: 1, right: 1, bottom: 0 },
    tooltip: {
      ...trendTooltip(colors), appendTo: 'body',
      valueFormatter: (value: number, index: number) => {
        if (!index) return String(value)
        const delta = value - values[index - 1]
        return value + '（较上期 ' + (delta >= 0 ? '+' : '') + delta + '）'
      },
    },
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
          colorStops: [{ offset: 0, color: green ? colors.successSoft : colors.accentSoft }, { offset: 1, color: color + '0b' }],
        },
      },
    }],
  }
}

export function keywordOption(rows: { keyword: string; count: number }[], colors: ChartColors): EChartsCoreOption {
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
    tooltip: { ...chartTooltip(colors), trigger: 'axis', axisPointer: { type: 'shadow' }, valueFormatter: (value: number) => compactCount(value) },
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
