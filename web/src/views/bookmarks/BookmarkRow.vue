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

const props = defineProps<{ item: Bookmark }>()
const emit = defineEmits<{ edit: []; remove: [] }>()

const url = computed(() => asWebUrl(props.item.url))
const mark = computed(() => bookmarkMark(url.value))
const language = computed(() => props.item.badges.find(({ lang }) => lang)?.lang)
const stars = computed(() => props.item.badges.find((badge) => badge.stars)?.stars)
const status: Record<EnrichStatus, string> = {
  pending: '等待整理标签', running: '正在整理标签', ready: '标签处理完成', failed: '标签整理失败',
}

function onCommand(command: string) {
  if (command === 'edit') emit('edit')
  if (command === 'remove') emit('remove')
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
        <ElDropdown trigger="click" @command="onCommand">
          <button class="bookmark-menu" type="button" :aria-label="`操作 ${item.title}`">
            <Ellipsis :size="17" aria-hidden="true" />
          </button>
          <template #dropdown>
            <ElDropdownMenu>
              <ElDropdownItem command="edit">编辑收藏</ElDropdownItem>
              <ElDropdownItem command="remove" divided>删除收藏</ElDropdownItem>
            </ElDropdownMenu>
          </template>
        </ElDropdown>
      </div>

      <div class="bookmark-tags">
        <span v-for="tag in item.tags.slice(0, 3)" :key="tag" class="bookmark-tag">{{ tag }}</span>
        <span v-if="item.enrich_status !== 'ready'" class="enrich-badge" :title="item.error_msg || undefined" :data-status="item.enrich_status">
          <Sparkles :size="12" aria-hidden="true" />{{ status[item.enrich_status] }}
        </span>
      </div>
    </div>
  </li>
</template>
