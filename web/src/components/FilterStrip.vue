<script setup lang="ts">
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import { onMounted, onUnmounted, ref } from 'vue'

const viewport = ref<HTMLElement>()
const left = ref(false)
const right = ref(false)
let observer: ResizeObserver | undefined

function measure() {
  const el = viewport.value
  if (!el) return
  left.value = el.scrollLeft > 1
  right.value = el.scrollLeft + el.clientWidth < el.scrollWidth - 1
}

function move(direction: number) {
  const el = viewport.value
  if (!el) return
  const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
  el.scrollBy({ left: direction * el.clientWidth * .65, behavior: reduced ? 'instant' : 'smooth' })
}

onMounted(() => {
  observer = new ResizeObserver(measure)
  if (viewport.value) {
    observer.observe(viewport.value)
    if (viewport.value.firstElementChild) observer.observe(viewport.value.firstElementChild)
  }
})
onUnmounted(() => observer?.disconnect())
</script>

<template>
  <div class="filter-strip" :data-left="left" :data-right="right">
    <button v-show="left" type="button" class="filter-prev" aria-label="向左查看更多筛选" @click="move(-1)"><ChevronLeft :size="15" /></button>
    <div ref="viewport" class="filter-viewport" @scroll.passive="measure"><slot /></div>
    <button v-show="right" type="button" class="filter-next" aria-label="向右查看更多筛选" @click="move(1)"><ChevronRight :size="15" /></button>
  </div>
</template>
