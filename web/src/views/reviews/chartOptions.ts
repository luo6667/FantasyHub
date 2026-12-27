import type { EChartsCoreOption } from 'echarts/core'
import { defineAsyncComponent } from 'vue'
import type { ReviewStats } from '../../types/reviews'
import { masteryInfo, masteryStates } from './presentation'

export const ReviewChart = defineAsyncComponent(() => import('../../components/WorkbenchChart.vue'))

export function forgettingOption(points: ReviewStats['forgetting_curve']): EChartsCoreOption {
  return {
    animation: false,
    grid: { top: 13, left: 36, right: 13, bottom: 23 },
    xAxis: {
      type: 'category', boundaryGap: false, data: points.map(({ day }) => day === 0 ? '今天' : day + '天'),
      axisLine: { lineStyle: { color: '#dec9ac' } }, axisTick: { show: false },
      axisLabel: { color: '#6e5741', fontSize: 10, interval: 0 },
      splitLine: { show: true, lineStyle: { color: '#eadbc6', type: 'dashed' } },
    },
    yAxis: {
      type: 'value', min: 0, max: 100, interval: 25,
      axisLabel: { color: '#6e5741', fontSize: 10, formatter: '{value}%' },
      splitLine: { lineStyle: { color: '#eadbc6', type: 'dashed' } },
    },
    tooltip: { trigger: 'axis', valueFormatter: (value: unknown) => String(value) + '%' },
    series: [{
      name: '估计记忆保持率',
      type: 'line',
      data: points.map(({ retention }) => retention),
      smooth: 0.27,
      symbolSize: 6,
      itemStyle: { color: '#9f602d' },
      lineStyle: { width: 1.8, color: '#9f602d' },
      areaStyle: { color: { type: 'linear', x: 0, y: 0, x2: 0, y2: 1, colorStops: [
        { offset: 0, color: '#d5a769a3' }, { offset: 1, color: '#f7e8d71b' },
      ] } },
    }],
  }
}

export function masteryOption(counts: ReviewStats['mastery_distribution']): EChartsCoreOption {
  return {
    animation: false,
    tooltip: { trigger: 'item', formatter: '{b}：{c} 张 ({d}%)' },
    series: [{
      type: 'pie',
      radius: ['64%', '97%'],
      stillShowZeroSum: false,
      label: { show: false },
      labelLine: { show: false },
      itemStyle: { borderColor: '#fff7e8', borderWidth: 1 },
      data: masteryStates.map((state) => ({
        name: masteryInfo[state].label, value: counts[state], itemStyle: { color: masteryInfo[state].color },
      })),
    }],
  }
}
