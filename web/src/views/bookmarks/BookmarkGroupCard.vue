<script setup lang="ts">
import { ArrowRight } from '@lucide/vue'
import type { Bookmark, BookmarkGroups, Purpose } from '../../types/bookmarks'
import BookmarkRow from './BookmarkRow.vue'
import { categoryIcon } from './catalog'

defineProps<{
  group: BookmarkGroups['groups'][number]
  showAll: boolean
  focusedId: string
}>()

defineEmits<{
  select: [purpose: Purpose]
  edit: [item: Bookmark]
  remove: [item: Bookmark]
}>()
</script>

<template>
  <section class="bookmark-group" :data-purpose="group.purpose" :aria-labelledby="`group-${group.purpose}`">
    <div class="bookmark-group-body">
      <header class="group-heading">
        <div class="purpose-mark">
          <component :is="categoryIcon(group.icon)" :size="25" aria-hidden="true" />
        </div>
        <div class="min-w-0 flex-1">
          <h2 :id="`group-${group.purpose}`">{{ group.name }}</h2>
        </div>
        <button
          v-if="showAll && group.count"
          type="button"
          class="group-count"
          :aria-label="`查看全部${group.name}收藏`"
          @click="$emit('select', group.purpose)"
        >
          查看全部 <ArrowRight :size="15" aria-hidden="true" />
        </button>
        <span v-else-if="!showAll" class="group-count">{{ group.count }} 项</span>
      </header>

      <ul v-if="group.items.length" class="group-items">
        <BookmarkRow
          v-for="item in group.items"
          :key="item.id"
          :item="item"
          :data-result="item.id === focusedId || undefined"
          @edit="$emit('edit', item)"
          @remove="$emit('remove', item)"
        />
      </ul>
      <p v-else class="group-empty">暂无收藏</p>
    </div>

  </section>
</template>
