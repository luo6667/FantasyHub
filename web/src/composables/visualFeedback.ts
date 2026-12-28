import type { ObjectDirective } from 'vue'

const imageCleanups = new WeakMap<HTMLImageElement, () => void>()
export const vImageReveal: ObjectDirective<HTMLImageElement> = {
  mounted(image) {
    function settle() {
      image.classList.remove('image-pending')
      if (image.naturalWidth) image.classList.add('image-revealed')
    }
    if (image.complete) return
    image.classList.add('image-pending')
    image.addEventListener('load', settle, { once: true })
    image.addEventListener('error', settle, { once: true })
    imageCleanups.set(image, () => {
      image.removeEventListener('load', settle)
      image.removeEventListener('error', settle)
    })
  },
  unmounted(image) { imageCleanups.get(image)?.(); imageCleanups.delete(image) },
}

export function spotlightMove(event: PointerEvent) {
  if (event.pointerType !== 'mouse' || matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const element = event.currentTarget as HTMLElement
  const bounds = element.getBoundingClientRect()
  element.style.setProperty('--spot-x', event.clientX - bounds.left + 'px')
  element.style.setProperty('--spot-y', event.clientY - bounds.top + 'px')
}
