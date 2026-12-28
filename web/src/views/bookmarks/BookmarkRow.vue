<script setup lang="ts">
import { vImageReveal } from '../../composables/visualFeedback'
import { BookOpen, Ellipsis, Sparkles, Star } from '@lucide/vue'
import { ElDropdown, ElDropdownItem, ElDropdownMenu } from 'element-plus'
import 'element-plus/es/components/dropdown/style/css'
import 'element-plus/es/components/dropdown-item/style/css'
import 'element-plus/es/components/dropdown-menu/style/css'
import { computed } from 'vue'
import type { Bookmark, EnrichStatus } from '../../types/bookmarks'
import { asWebUrl, bookmarkMark } from './catalog'

const props = defineProps<{ item: Bookmark; busy: boolean }>()
const emit = defineEmits<{ edit: []; remove: []; enrich: [] }>()

const url = computed(() => asWebUrl(props.item.url))
const mark = computed(() => bookmarkMark(url.value))
const language = computed(() => props.item.badges.find(({ lang }) => lang)?.lang)
const stars = computed(() => props.item.badges.find((badge) => badge.stars)?.stars)
const status: Record<EnrichStatus, string> = {
  pending: '等待整理', running: 'AI 整理中', ready: 'AI 已总结', failed: '整理失败',
}

const summary = computed(() => props.item.summary || props.item.error_msg ||
  (props.item.enrich_status === 'failed' ? '暂时无法生成摘要，仍可打开原链接。' : props.item.domain))

function onCommand(command: string) {
  if (command === 'edit') emit('edit')
  if (command === 'remove') emit('remove')
  if (command === 'enrich') emit('enrich')
}
</script>

<template>
  <li class="bookmark-row">
    <div class="project-mark" aria-hidden="true">
      <img v-image-reveal v-if="mark" :src="mark" alt="" width="46" height="46" />
      <BookOpen v-else :size="22" />
    </div>

    <div class="bookmark-row-content">
      <div class="bookmark-row-heading">
        <a v-if="url" :href="url.href" :title="item.title" target="_blank" rel="noopener noreferrer" class="bookmark-title">
          {{ item.title }}
        </a>
        <span v-else class="bookmark-title" :title="item.title">{{ item.title }}</span>
        <span v-if="language" class="language-pill" :data-lang="language">{{ language }}</span>
        <span v-if="stars" class="star-count" :aria-label="`${stars} Stars`">
          <Star :size="13" aria-hidden="true" /> {{ stars }}
        </span>
        <ElDropdown trigger="click" :disabled="busy" @command="onCommand">
          <button class="bookmark-menu" type="button" :aria-label="`操作 ${item.title}`" :disabled="busy">
            <Ellipsis :size="17" aria-hidden="true" />
          </button>
          <template #dropdown>
            <ElDropdownMenu>
              <ElDropdownItem command="edit">编辑收藏</ElDropdownItem>
              <ElDropdownItem command="enrich" :disabled="item.enrich_status === 'running' || item.enrich_status === 'pending'">
                重新生成摘要
              </ElDropdownItem>
              <ElDropdownItem command="remove" divided>删除收藏</ElDropdownItem>
            </ElDropdownMenu>
          </template>
        </ElDropdown>
      </div>

      <p class="bookmark-summary" :title="summary">{{ summary }}</p>
      <div class="bookmark-tags">
        <span v-for="tag in item.tags.slice(0, 3)" :key="tag" class="bookmark-tag">{{ tag }}</span>
        <span class="enrich-badge" :data-status="item.enrich_status">
          <Sparkles :size="12" aria-hidden="true" />{{ status[item.enrich_status] }}
        </span>
      </div>
    </div>
  </li>
</template>
