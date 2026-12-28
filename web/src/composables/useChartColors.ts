import { computed } from 'vue'
import { useTheme } from './useTheme'

const names = ['paper', 'ink', 'muted', 'line', 'line-strong', 'accent', 'success', 'warning', 'danger', 'info'] as const
type ChartColorName = typeof names[number]
export type ChartColors = Record<ChartColorName, string>

export function useChartColors() {
  const { theme } = useTheme()
  return computed(() => {
    const root = document.querySelector<HTMLElement>('html[data-theme="' + theme.value + '"]') ?? document.documentElement
    const styles = getComputedStyle(root)
    return Object.fromEntries(names.map((name) => [name, styles.getPropertyValue('--color-' + name).trim()])) as ChartColors
  })
}
