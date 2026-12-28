import type { EChartsCoreOption } from 'echarts/core'
import { defineAsyncComponent } from 'vue'
import ChartLoading from '../../components/ChartLoading.vue'
import type { ChartColors } from '../../composables/useChartColors'
import type { CiStatus, PrOverview } from '../../types/prs'
import { chartDate, ciInfo } from './presentation'

export const PrChart = defineAsyncComponent({ loader: () => import('../../components/WorkbenchChart.vue'), loadingComponent: ChartLoading })

export const ciStatuses: CiStatus[] = ['passed', 'failed', 'pending', 'unknown']

export function ciChart(distribution: PrOverview['ci_distribution'], colors: ChartColors): EChartsCoreOption {
  return {
    animation: false,
    tooltip: { backgroundColor: colors.paper, borderColor: colors['line-strong'], textStyle: { color: colors.ink }, trigger: 'item', formatter: '{b}：{c} 项 ({d}%)' },
    series: [{
      type: 'pie',
      radius: ['69%', '98%'],
      center: ['50%', '50%'],
      startAngle: 90,
      stillShowZeroSum: false,
      label: { show: false },
      labelLine: { show: false },
      itemStyle: { borderColor: colors.paper, borderWidth: 1 },
      data: ciStatuses.map((key) => ({
        name: ciInfo[key].label, value: distribution[key], itemStyle: { color: colors[ciInfo[key].color] },
      })),
    }],
  }
}

export function activityChart(points: PrOverview['activity_trend'], colors: ChartColors): EChartsCoreOption {
  const cumulative = { opened: 0, merged: 0 }
  const series = points.map(({ opened, merged }) => {
    cumulative.opened += opened
    cumulative.merged += merged
    return { ...cumulative }
  })
  const draw = (name: string, key: keyof typeof cumulative, color: string) => ({
    name, type: 'line', data: series.map((point) => point[key]), smooth: 0.18, showSymbol: false,
    itemStyle: { color },
    lineStyle: { color, width: 1.6 },
    areaStyle: { color: { type: 'linear', x: 0, y: 0, x2: 0, y2: 1, colorStops: [
      { offset: 0, color: color + '65' }, { offset: 1, color: color + '0d' },
    ] } },
  })

  return {
    animation: false,
    grid: { top: 9, left: 9, right: 12, bottom: 24 },
    tooltip: { backgroundColor: colors.paper, borderColor: colors['line-strong'], textStyle: { color: colors.ink }, trigger: 'axis', confine: true, axisPointer: { type: 'line', lineStyle: { color: colors.muted } }, valueFormatter: (value: unknown) => String(value) + ' 个' },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: points.map(({ date }) => chartDate(date)),
      axisLine: { lineStyle: { color: colors['line-strong'] } },
      axisTick: { show: false },
      axisLabel: { color: colors.muted, margin: 8, fontSize: 10 },
    },
    yAxis: {
      type: 'value', minInterval: 1, show: false,
      max: Math.max(cumulative.opened, cumulative.merged, 1) + 1,
    },
    series: [draw('新增', 'opened', colors.accent), draw('已合并', 'merged', colors.success)],
  }
}
