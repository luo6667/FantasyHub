<script setup lang="ts">
import { ArrowRight, Sparkles } from '@lucide/vue'
import type { Bookmark, BookmarkGroups, Purpose } from '../../types/bookmarks'
import BookmarkRow from './BookmarkRow.vue'
import { purposeInfo } from './catalog'

defineProps<{
  group: BookmarkGroups['groups'][number]
  showAll: boolean
  focusedId: string
  busyIds: ReadonlySet<string>
}>()

defineEmits<{
  select: [purpose: Purpose]
  edit: [item: Bookmark]
  remove: [item: Bookmark]
  enrich: [item: Bookmark]
}>()
</script>

<template>
  <section class="bookmark-group" :data-purpose="group.purpose" :aria-labelledby="`group-${group.purpose}`">
    <div class="bookmark-group-body">
      <header class="group-heading">
        <div class="purpose-mark">
          <component :is="purposeInfo[group.purpose].icon" :size="25" aria-hidden="true" />
        </div>
        <div class="min-w-0 flex-1">
          <h2 :id="`group-${group.purpose}`">{{ purposeInfo[group.purpose].label }}</h2>
          <p>{{ purposeInfo[group.purpose].description }}</p>
        </div>
        <button v-if="showAll" type="button" class="group-count" @click="$emit('select', group.purpose)">
          {{ group.count }} 项 <ArrowRight :size="15" aria-hidden="true" />
        </button>
        <span v-else class="group-count">{{ group.count }} 项</span>
      </header>

      <div v-if="group.ai_summary && group.items.length" class="group-digest">
        <Sparkles :size="19" aria-hidden="true" />
        <p><strong>AI 摘要</strong><span>{{ group.ai_summary }}</span></p>
      </div>

      <ul v-if="group.items.length" class="group-items">
        <BookmarkRow
          v-for="item in group.items"
          :key="item.id"
          :item="item"
          :busy="busyIds.has(item.id)"
          :data-result="item.id === focusedId || undefined"
          @edit="$emit('edit', item)"
          @remove="$emit('remove', item)"
          @enrich="$emit('enrich', item)"
        />
      </ul>
      <p v-else class="group-empty">暂无收藏</p>
    </div>

    <button v-if="showAll && group.items.length" type="button" class="group-footer" @click="$emit('select', group.purpose)">
      查看全部 {{ group.count }} 项 <ArrowRight :size="14" aria-hidden="true" />
    </button>
  </section>
</template>
