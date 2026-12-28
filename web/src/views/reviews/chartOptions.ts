import type { EChartsCoreOption } from 'echarts/core'
import { chartTooltip, type ChartColors } from '../../composables/useChartColors'
import type { ReviewStats } from '../../types/reviews'
import { masteryInfo, masteryStates } from './presentation'

export { AsyncChart as ReviewChart } from '../../components/asyncChart'

export function forgettingOption(points: ReviewStats['forgetting_curve'], colors: ChartColors): EChartsCoreOption {
  return {
    animation: false,
    grid: { top: 13, left: 36, right: 13, bottom: 23 },
    xAxis: {
      type: 'category', boundaryGap: false, data: points.map(({ day }) => day === 0 ? '今天' : day + '天'),
      axisLine: { lineStyle: { color: colors.axis } }, axisTick: { show: false },
      axisLabel: { color: colors.muted, fontSize: 10, interval: 0 },
      splitLine: { show: true, lineStyle: { color: colors.grid, type: 'dashed' } },
    },
    yAxis: {
      type: 'value', min: 0, max: 100, interval: 25,
      axisLabel: { color: colors.muted, fontSize: 10, formatter: '{value}%' },
      splitLine: { lineStyle: { color: colors.grid, type: 'dashed' } },
    },
    tooltip: { ...chartTooltip(colors), trigger: 'axis', valueFormatter: (value: unknown) => String(value) + '%' },
    series: [{
      name: '估计记忆保持率',
      type: 'line',
      data: points.map(({ retention }) => retention),
      smooth: 0.27,
      symbolSize: 6,
      itemStyle: { color: colors.accent },
      lineStyle: { width: 1.8, color: colors.accent },
      areaStyle: { color: { type: 'linear', x: 0, y: 0, x2: 0, y2: 1, colorStops: [
        { offset: 0, color: colors.accentSoft }, { offset: 1, color: colors.accent + '09' },
      ] } },
    }],
  }
}

export function masteryOption(counts: ReviewStats['mastery_distribution'], colors: ChartColors): EChartsCoreOption {
  return {
    animation: false,
    tooltip: { ...chartTooltip(colors), trigger: 'item', formatter: '{b}：{c} 张 ({d}%)' },
    series: [{
      type: 'pie',
      radius: ['64%', '97%'],
      stillShowZeroSum: false,
      label: { show: false },
      labelLine: { show: false },
      itemStyle: { borderColor: colors.pieBorder, borderWidth: 1 },
      data: masteryStates.map((state) => ({
        name: masteryInfo[state].label, value: counts[state], itemStyle: { color: colors[masteryInfo[state].color] },
      })),
    }],
  }
}
