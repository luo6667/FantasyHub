<script setup lang="ts">
import { Repeat2 } from '@lucide/vue'
import { ref, shallowRef, watch } from 'vue'
import { request } from '../../api'
import type { TrendingStreak, WeeklyReport } from '../../types/reports'
import { webHref } from './presentation'

const props = defineProps<{ report: WeeklyReport }>()
const streaks = shallowRef<TrendingStreak[]>([])
const status = ref<'loading' | 'ready' | 'error'>('loading')
const retry = ref(0)

watch([() => props.report, retry], async ([report], _, onCleanup) => {
  streaks.value = []
  if (report.status !== 'ready') {
    status.value = 'ready'
    return
  }
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  status.value = 'loading'
  try {
    const result = await request('reportStreaks', report.issue_key, { signal: controller.signal })
    if (!controller.signal.aborted) {
      streaks.value = result
      status.value = 'ready'
    }
  } catch {
    if (!controller.signal.aborted) status.value = 'error'
  }
}, { immediate: true })
</script>

<template>
  <section class="report-panel report-streaks" aria-labelledby="report-streaks-title" :aria-busy="status === 'loading'">
    <h2 id="report-streaks-title"><Repeat2 :size="16" aria-hidden="true" />连续上榜</h2>
    <ul v-if="streaks.length">
      <li v-for="project in streaks" :key="project.url">
        <a v-if="webHref(project.url)" :href="webHref(project.url)" target="_blank" rel="noopener noreferrer">{{ project.name }}</a>
        <span v-else>{{ project.name }}</span>
        <span class="report-streak-weeks">连续 {{ project.weeks }} 周</span>
      </li>
    </ul>
    <p v-else-if="status === 'loading'" class="report-empty" role="status">正在查询上榜记录…</p>
    <p v-else-if="status === 'error'" class="report-empty" role="alert">
      上榜记录加载失败。<button type="button" class="report-link" @click="retry++">重试</button>
    </p>
    <p v-else-if="report.status !== 'ready'" class="report-empty">本期周报生成后显示。</p>
    <p v-else class="report-empty">暂无连续两周上榜的项目。</p>
  </section>
</template>
