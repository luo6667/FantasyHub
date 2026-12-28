<script setup lang="ts">
import { Check, Copy } from '@lucide/vue'
import { ElMessage } from 'element-plus'
import { onUnmounted, ref } from 'vue'

const props = defineProps<{ value: string; label: string; iconOnly?: boolean }>()
const copied = ref(false)
let reset: ReturnType<typeof setTimeout> | undefined

async function copy() {
  try {
    await navigator.clipboard.writeText(props.value)
    clearTimeout(reset)
    copied.value = true
    reset = setTimeout(() => { copied.value = false }, 1600)
  } catch {
    ElMessage.warning('剪贴板不可用，请手动选择并复制文本。')
  }
}

onUnmounted(() => clearTimeout(reset))
</script>

<template>
  <button type="button" class="copy-feedback" :data-copied="copied" :aria-label="label" :title="label" @click="copy">
    <Transition name="copy-icon" mode="out-in">
      <Check v-if="copied" key="check" :size="15" aria-hidden="true" />
      <Copy v-else key="copy" :size="15" aria-hidden="true" />
    </Transition>
    <span v-if="!iconOnly || copied" aria-hidden="true">{{ copied ? '已复制' : label }}</span>
    <span class="sr-only" role="status">{{ copied ? '已复制' : '' }}</span>
  </button>
</template>
