<script setup lang="ts">
import { ElMessage } from 'element-plus'
import 'element-plus/es/components/message/style/css'
import { onMounted, onUnmounted, watch } from 'vue'
import { RouterView } from 'vue-router'
import AppHeader from '../components/AppHeader.vue'
import { useWorkbenchStore } from '../stores/workbench'
import '../styles/workbench.css'

const workbench = useWorkbenchStore()

watch(() => workbench.alerts[0]?.key, (key) => {
  const alert = workbench.alerts[0]
  if (key && alert) ElMessage({
    message: alert.title, type: alert.tone, duration: 2600, offset: 74, customClass: 'workbench-toast',
  })
})

onMounted(() => { void workbench.start() })
onUnmounted(workbench.stop)
</script>

<template>
  <div class="app-layout min-h-dvh bg-workspace">
    <AppHeader />
    <main id="main-content" class="w-full px-(--page-gutter)">
      <RouterView v-slot="{ Component, route }">
        <Transition name="module-enter">
          <component :is="Component" :key="route.name" />
        </Transition>
      </RouterView>
    </main>
  </div>
</template>
