<script setup lang="ts">
import { ArrowRight, Bell } from '@lucide/vue'
import { ElDialog } from 'element-plus'
import 'element-plus/es/components/dialog/style/css'
import { useRouter } from 'vue-router'
import { useWorkbenchStore } from '../stores/workbench'
import type { WorkbenchAlert } from '../stores/workbench'

const open = defineModel<boolean>({ required: true })
const workbench = useWorkbenchStore()
const router = useRouter()

function view(alert: WorkbenchAlert) {
  open.value = false
  void router.push({ name: alert.page, query: alert.query })
}
</script>

<template>
  <ElDialog v-model="open" title="工作台提醒" width="min(32rem, calc(100vw - 2rem))" append-to-body>
    <section class="workbench-alerts" aria-label="最近提醒">
      <p v-if="workbench.realtime === 'connecting'" class="workbench-search-state" role="status">正在连接实时提醒…</p>
      <p v-else-if="workbench.realtime === 'disconnected'" class="workbench-search-state workbench-error" role="status">
        实时提醒连接已断开。<button type="button" class="workbench-text-button" @click="workbench.openRealtime">重新连接</button>
      </p>
      <p v-if="!workbench.alerts.length" class="workbench-search-state"><Bell :size="16" aria-hidden="true" /> 暂无提醒。</p>
      <ul v-else class="workbench-alert-list">
        <li v-for="alert in workbench.alerts" :key="alert.key">
          <button type="button" class="workbench-result" @click="view(alert)">
            <span><strong>{{ alert.title }}</strong><small v-if="alert.detail">{{ alert.detail }}</small></span>
            <ArrowRight :size="15" aria-hidden="true" />
          </button>
        </li>
      </ul>
      <button v-if="workbench.unread" type="button" class="workbench-text-button" @click="workbench.markAlertsRead">标记提醒已读</button>
    </section>
  </ElDialog>
</template>
