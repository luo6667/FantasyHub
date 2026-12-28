import { computed, ref, watch } from 'vue'

export type Theme = 'light' | 'dark'
const key = 'fantasy-theme'
const system = window.matchMedia('(prefers-color-scheme: dark)')
const preference = ref<Theme>()
const systemDark = ref(system.matches)

try {
  const saved = localStorage.getItem(key)
  if (saved === 'light' || saved === 'dark') preference.value = saved
} catch {
  // Theme switching also works when storage is unavailable.
}

system.addEventListener('change', (event) => { systemDark.value = event.matches })
const theme = computed(() => preference.value ?? (systemDark.value ? 'dark' : 'light'))

watch(theme, (mode) => {
  document.documentElement.dataset.theme = mode
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', mode === 'dark' ? '#0c0c0d' : '#f5f4f0')
}, { immediate: true, flush: 'sync' })

let switching = false

export function useTheme() {
  function applyTheme() {
    preference.value = theme.value === 'dark' ? 'light' : 'dark'
    try { localStorage.setItem(key, preference.value) } catch { /* session only */ }
  }

  async function toggleTheme(event?: MouseEvent) {
    if (switching) return
    if (!event || !document.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
      applyTheme()
      return
    }
    const button = (event.currentTarget as HTMLElement).getBoundingClientRect()
    const x = event.detail ? event.clientX : button.left + button.width / 2
    const y = event.detail ? event.clientY : button.top + button.height / 2
    const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y))
    const root = document.documentElement
    switching = true
    root.classList.add('theme-reveal')
    try {
      const transition = document.startViewTransition(applyTheme)
      await transition.ready
      root.animate({
        clipPath: ['circle(0px at ' + x + 'px ' + y + 'px)', 'circle(' + radius + 'px at ' + x + 'px ' + y + 'px)'],
      }, { duration: 420, easing: 'cubic-bezier(0.22, 1, 0.36, 1)', pseudoElement: '::view-transition-new(root)' })
      await transition.finished
    } catch {
      // A hidden document may skip the visual transition.
    } finally {
      root.classList.remove('theme-reveal')
      switching = false
    }
  }
  return { theme, toggleTheme }
}
