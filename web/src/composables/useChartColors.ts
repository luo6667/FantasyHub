import { computed } from 'vue'
import { useTheme } from './useTheme'

const tokens = {
  paper: 'color-paper', ink: 'color-ink', muted: 'chart-label', axis: 'chart-axis',
  grid: 'chart-grid', pieBorder: 'chart-pie-border', accent: 'chart-accent',
  accentSoft: 'chart-accent-soft', trendSuccess: 'chart-success', successSoft: 'chart-success-soft',
  success: 'color-success', warning: 'color-warning', danger: 'color-danger', info: 'color-info',
}
export type ChartColors = Record<keyof typeof tokens, string>

export function useChartColors() {
  const { theme } = useTheme()
  return computed(() => {
    const root = document.querySelector('html[data-theme="' + theme.value + '"]') ?? document.documentElement
    const styles = getComputedStyle(root)
    return Object.fromEntries(Object.entries(tokens).map(([key, token]) =>
      [key, styles.getPropertyValue('--' + token).trim()])) as ChartColors
  })
}

export function chartTooltip(colors: ChartColors) {
  return {
    backgroundColor: colors.paper, borderColor: colors.axis,
    textStyle: { color: colors.ink, fontSize: 12 },
    transitionDuration: 0,
  }
}

export function trendTooltip(colors: ChartColors) {
  const line = { color: colors.muted, width: 1 }
  return {
    ...chartTooltip(colors), trigger: 'axis',
    axisPointer: { type: 'cross', label: { show: false }, lineStyle: line, crossStyle: line },
  }
}
