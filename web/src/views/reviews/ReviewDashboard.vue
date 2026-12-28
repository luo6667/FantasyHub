<script setup lang="ts">
import { ArrowRight, ChevronDown, History, Star } from '@lucide/vue'
import { computed, ref } from 'vue'
import { useChartColors } from '../../composables/useChartColors'
import type { ReviewStats } from '../../types/reviews'
import { forgettingOption, masteryOption, ReviewChart } from './chartOptions'
import { masteryInfo, masteryStates } from './presentation'
import ReviewRecords from './ReviewRecords.vue'

const props = defineProps<{ stats: ReviewStats }>()
defineEmits<{ records: [] }>()
const colors = useChartColors()
const details = ref(false)
const curve = computed(() => [...props.stats.forgetting_curve].sort((a, b) => a.day - b.day))
const forgetting = computed(() => forgettingOption(curve.value, colors.value))
const counts = computed(() => props.stats.mastery_distribution)
const total = computed(() => masteryStates.reduce((sum, key) => sum + counts.value[key], 0))
const percent = computed(() => total.value ? Math.round(100 * counts.value.mastered / total.value) : 0)
const mastery = computed(() => masteryOption(counts.value, colors.value))
const masteryLabel = computed(() => '记忆掌握分布，' + masteryStates.map((key) => masteryInfo[key].label + ' ' + counts.value[key] + ' 张').join('，'))
const reviewed = computed(() => props.stats.today_progress.reviewed_count)
const due = computed(() => props.stats.today_progress.due_count)
const todaysTotal = computed(() => reviewed.value + due.value)
</script>

<template>
  <aside class="rv-dashboard" aria-label="复习统计">
    <section class="rv-panel rv-curve" aria-labelledby="rv-curve-title">
      <header class="rv-panel-header">
        <div><h2 id="rv-curve-title">遗忘曲线</h2><p>复习间隔与估计记忆保持率</p></div>
        <button type="button" class="rv-link" :aria-expanded="details" aria-controls="rv-curve-details" @click="details = !details">
          详情 <ChevronDown :size="14" class="fold-chevron" aria-hidden="true" />
        </button>
      </header>
      <div v-if="curve.length" class="rv-curve-plot">
        <ReviewChart :option="forgetting" label="复习后随时间变化的估计记忆保持率" />
      </div>
      <p v-else class="rv-muted rv-record-empty">暂无曲线数据。</p>
      <div id="rv-curve-details" class="animated-fold" :data-open="details" :inert="!details">
        <div class="animated-fold-inner"><p class="rv-curve-details">曲线是保持率的参考估计。对卡片评分后，系统会按 1、3 或 7 天安排下次复习。</p></div>
      </div>
    </section>

    <section class="rv-panel rv-mastery" aria-labelledby="rv-mastery-title">
      <header class="rv-panel-header">
        <div><h2 id="rv-mastery-title">记忆掌握分布</h2><p>共 {{ total }} 张知识库卡片</p></div>
      </header>
      <div class="rv-mastery-content">
        <div class="rv-mastery-ring">
          <ReviewChart v-if="total" class="rv-donut" :option="mastery" :label="masteryLabel" />
          <div v-else class="rv-donut-empty"></div>
          <div class="rv-donut-center"><strong>{{ percent }}%</strong><span>已掌握</span></div>
        </div>
        <dl class="rv-mastery-legend">
          <div v-for="key in masteryStates" :key="key" :data-mastery="key" :style="{ '--mastery-color': colors[masteryInfo[key].color] }">
            <dt>{{ masteryInfo[key].label }}</dt><dd>{{ counts[key] }} 张</dd>
          </div>
        </dl>
      </div>
    </section>

    <section class="rv-panel rv-history" aria-labelledby="rv-history-title">
      <header class="rv-panel-header">
        <div><h2 id="rv-history-title"><History :size="18" aria-hidden="true" /> 最近复习记录</h2></div>
        <button v-if="stats.recent_reviews.length > 3" type="button" class="rv-link" @click="$emit('records')">
          全部 <ArrowRight :size="14" aria-hidden="true" />
        </button>
      </header>
      <ReviewRecords :records="stats.recent_reviews.slice(0, 3)" />
    </section>

    <section class="rv-panel rv-today" aria-labelledby="rv-today-title">
      <div>
        <h2 id="rv-today-title"><Star :size="17" aria-hidden="true" /> 今日进度</h2>
        <p>已复习 <strong>{{ reviewed }}</strong> 次 · 待复习 <strong>{{ due }}</strong> 张</p>
      </div>
      <progress v-if="todaysTotal" :value="reviewed" :max="todaysTotal" aria-label="今日复习完成进度"></progress>
    </section>
  </aside>
</template>
