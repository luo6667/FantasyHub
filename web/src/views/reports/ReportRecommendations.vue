<script setup lang="ts">
import { vImageReveal } from '../../composables/visualFeedback'
import { ArrowRight, Bookmark, CircleCheck, GitFork, Heart, Sparkles, Star } from '@lucide/vue'
import { computed, ref } from 'vue'
import type { Recommendation } from '../../types/reports'
import { compactCount, projectMark, webHref } from './presentation'

const props = defineProps<{ items: Recommendation[]; saving: ReadonlySet<string> }>()
defineEmits<{ bookmark: [item: Recommendation] }>()

const expanded = ref(false)
const visible = computed(() => expanded.value ? props.items : props.items.slice(0, 3))
const available = computed(() => props.items.filter(({ is_bookmarked }) => !is_bookmarked).length)
</script>

<template>
  <section class="report-panel report-recommendations" aria-labelledby="report-recommend-title">
    <header class="report-panel-heading">
      <div class="report-heading-text">
        <span class="report-recommend-icon"><Sparkles :size="21" aria-hidden="true" /></span>
        <div>
          <h2 id="report-recommend-title">与我相关的推荐</h2>
          <p>结合你的收藏与技术方向</p>
        </div>
      </div>
      <span v-if="items.length" class="report-recommend-count">
        <span aria-hidden="true"></span>{{ available ? available + ' 项待收藏' : '已全部收藏' }}
      </span>
    </header>

    <ul v-if="visible.length" class="report-recommend-list">
      <li v-for="item in visible" :key="item.url" class="report-recommend-row">
        <div class="report-repo-mark">
          <img v-image-reveal v-if="projectMark(item.url)" :src="projectMark(item.url)" alt="" width="43" height="43" />
          <GitFork v-else :size="22" aria-hidden="true" />
        </div>
        <div class="report-recommend-content">
          <div class="report-repo-heading">
            <h3><component :is="webHref(item.url) ? 'a' : 'span'" :href="webHref(item.url)" target="_blank" rel="noopener noreferrer">{{ item.title }}</component></h3>
            <span v-if="item.lang" class="report-tag report-language" :data-lang="item.lang">{{ item.lang }}</span>
            <span v-for="tag in item.tags.filter((value) => value !== item.lang).slice(0, 2)" :key="tag" class="report-tag">{{ tag }}</span>
          </div>
          <p class="report-recommend-desc">{{ item.desc }}</p>
          <p class="report-recommend-reason">
            <span><Heart :size="13" aria-hidden="true" /> 收藏相关</span>
            {{ item.reason }}
          </p>
        </div>
        <div class="report-recommend-actions">
          <span class="report-recommend-stars"><Star :size="15" aria-hidden="true" /> {{ compactCount(item.stars) }}</span>
          <button
            type="button"
            class="report-button"
            :class="{ 'report-primary': !item.is_bookmarked, 'report-bookmarked': item.is_bookmarked }"
            :disabled="saving.has(item.url) || item.is_bookmarked"
            :aria-label="(item.is_bookmarked ? '已收藏 ' : '一键收藏 ') + item.title"
            @click="$emit('bookmark', item)"
          >
            <component :is="item.is_bookmarked ? CircleCheck : Bookmark" :size="14" aria-hidden="true" />
            {{ item.is_bookmarked ? '已收藏' : saving.has(item.url) ? '收藏中…' : '一键收藏' }}
          </button>
        </div>
      </li>
    </ul>
    <p v-else class="report-empty">本期暂无相关推荐。</p>
    <button v-if="items.length > 3" type="button" class="report-panel-more report-link" @click="expanded = !expanded">
      {{ expanded ? '收起' : '查看全部推荐' }} <ArrowRight :size="14" aria-hidden="true" />
    </button>
  </section>
</template>
