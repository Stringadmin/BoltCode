<script setup lang="ts">
import { ChevronDown, LoaderCircle } from '@lucide/vue'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { t } from './i18n'

const props = defineProps<{ command: string; output: string; startedAt: number }>()
const details = ref<HTMLDetailsElement>()
const log = ref<HTMLPreElement>()
const expanded = ref(false)
const now = ref(performance.now())
let timer: ReturnType<typeof setInterval> | undefined
const duration = computed(() => {
  const seconds = Math.max(0, Math.floor((now.value - props.startedAt) / 1000))
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
})

function scrollToEnd() {
  if (log.value) log.value.scrollTop = log.value.scrollHeight
}

function toggle() {
  expanded.value = !!details.value?.open
  if (expanded.value) void nextTick(scrollToEnd)
}

watch(() => props.output, () => {
  const region = log.value
  if (!region || region.scrollHeight - region.scrollTop - region.clientHeight <= 3) void nextTick(scrollToEnd)
})
onMounted(() => { timer = setInterval(() => { now.value = performance.now() }, 250) })
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <details ref="details" class="live-command" @toggle="toggle">
    <summary>
      <LoaderCircle class="spinning" aria-hidden="true" />
      <span>{{ t('命令运行中') }}</span>
      <code :title="command">{{ command }}</code>
      <span class="live-command-time" :title="t('用时')">{{ duration }}</span>
      <ChevronDown class="activity-chevron" aria-hidden="true" />
    </summary>
    <div v-if="expanded" class="live-command-output">
      <pre v-if="output" ref="log" tabindex="0" :aria-label="t('最近的命令输出')" @wheel.stop @keydown.stop>{{ output }}</pre>
      <p v-else>{{ t('正在等待命令输出…') }}</p>
    </div>
  </details>
</template>
