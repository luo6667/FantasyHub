import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import type { Directive } from 'vue'

const estimate = 92
const overscan = 150

export function useReportWindow<T>(rows: () => T[], enabled: () => boolean) {
  const viewport = ref<HTMLElement>()
  const scrollTop = ref(0)
  const viewportHeight = ref(0)
  const heights = shallowRef(new Map<number, number>())

  const offsets = computed(() => {
    const result = [0]
    rows().forEach((_, index) => result.push(result[index] + (heights.value.get(index) ?? estimate)))
    return result
  })
  const range = computed(() => {
    const items = rows()
    if (!enabled()) return { items, start: 0, before: 0, after: 0 }
    const positions = offsets.value
    const low = Math.max(0, scrollTop.value - overscan)
    const high = scrollTop.value + (viewportHeight.value || 460) + overscan
    const start = Math.max(0, positions.findIndex((offset) => offset > low) - 1)
    const boundary = positions.findIndex((offset) => offset >= high)
    const end = boundary < 0 ? items.length : boundary
    return { items: items.slice(start, end), start, before: positions[start], after: positions[items.length] - positions[end] }
  })

  let width = 0
  const observer = new ResizeObserver((entries) => {
    const next = new Map(heights.value)
    for (const entry of entries) {
      const el = entry.target as HTMLElement
      if (el === viewport.value) {
        viewportHeight.value = el.clientHeight
        if (width !== el.clientWidth) {
          width = el.clientWidth
          next.clear()
          for (const row of el.querySelectorAll<HTMLElement>('li[data-window-index]')) {
            next.set(Number(row.dataset.windowIndex), row.getBoundingClientRect().height)
          }
        }
      } else if (enabled() && viewport.value?.contains(el)) {
        next.set(Number(el.dataset.windowIndex), el.getBoundingClientRect().height)
      }
    }
    heights.value = next
  })
  const measureRow: Directive<HTMLElement, number> = {
    mounted(el) { observer.observe(el) },
    unmounted(el) { observer.unobserve(el) },
  }
  watch(viewport, (next, previous) => {
    if (previous) observer.unobserve(previous)
    if (next) observer.observe(next)
  })
  watch([rows, enabled], () => {
    heights.value = new Map()
    scrollTop.value = 0
    if (viewport.value) viewport.value.scrollTop = 0
  })
  onScopeDispose(() => observer.disconnect())

  return { viewport, range, measureRow, onScroll: () => { scrollTop.value = viewport.value?.scrollTop ?? 0 } }
}
