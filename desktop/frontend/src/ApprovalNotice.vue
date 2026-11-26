<script setup lang="ts">
import { Globe, Monitor, Terminal } from '@lucide/vue'
import type { Approval } from './native'

defineProps<{ approval: Approval }>()
const emit = defineEmits<{ answer: [allowed: boolean] }>()
</script>

<template>
  <div class="approval">
    <div><strong><Globe v-if="approval.kind === 'browser'" /><Monitor v-else-if="approval.kind === 'desktop'" /><Terminal v-else />
      {{ approval.kind === 'browser' ? '允许浏览器操作？' : approval.kind === 'desktop' ? '允许操作此窗口？' : '允许运行？' }}</strong><code>{{ approval.command }}</code></div>
    <div class="actions">
      <button class="action outline" type="button" @click="emit('answer', false)">拒绝</button>
      <button class="action primary" type="button" @click="emit('answer', true)">允许</button>
    </div>
  </div>
</template>
