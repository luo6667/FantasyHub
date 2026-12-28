import type { ObjectDirective } from 'vue'

const cleanups = new WeakMap<HTMLElement, () => void>()

export const vSegment: ObjectDirective<HTMLElement> = {
  mounted(rail) {
    function measure() {
      const active = rail.querySelector<HTMLElement>('[aria-pressed="true"], .router-link-active')
      rail.toggleAttribute('data-segment-ready', Boolean(active))
      if (!active) return
      rail.style.setProperty('--segment-x', active.offsetLeft + 'px')
      rail.style.setProperty('--segment-y', active.offsetTop + 'px')
      rail.style.setProperty('--segment-width', active.offsetWidth + 'px')
      rail.style.setProperty('--segment-height', active.offsetHeight + 'px')
    }

    rail.classList.add('segment-rail')
    let frame = 0
    const size = new ResizeObserver(() => {
      rail.setAttribute('data-resizing', '')
      measure()
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => rail.removeAttribute('data-resizing'))
    })
    size.observe(rail)
    const current = new MutationObserver(measure)
    current.observe(rail, { subtree: true, childList: true, attributes: true, attributeFilter: ['aria-pressed', 'class'] })
    measure()
    cleanups.set(rail, () => { cancelAnimationFrame(frame); size.disconnect(); current.disconnect() })
  },
  unmounted(rail) { cleanups.get(rail)?.(); cleanups.delete(rail) },
}
