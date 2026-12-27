<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import KnowledgeShared from './KnowledgeShared.vue'
import KnowledgeWorkbench from './KnowledgeWorkbench.vue'
import './knowledge.css'

const route = useRoute()
const token = computed(() => typeof route.query.share === 'string' ? route.query.share : '')
</script>

<template>
  <KnowledgeShared v-if="token" :key="token" :token="token" />
  <KnowledgeWorkbench v-else />
</template>
