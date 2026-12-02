<script setup lang="ts">
import { t } from './i18n'
import { computed } from 'vue'
import { ChevronDown, Globe, Monitor, Terminal } from '@lucide/vue'
import type { Approval } from './native'

const props = defineProps<{ approval: Approval }>()
const emit = defineEmits<{ answer: [allowed: boolean] }>()

const browserAccess = computed(() => props.approval.kind === 'browser_access')
const title = computed(() => {
  switch (props.approval.kind) {
    case 'shell_correction': return '按项目记忆改用 PowerShell？'
    case 'browser_access': return '允许 Agent 本轮使用浏览器？'
    case 'preview_start': return '启动本地项目预览？'
    case 'browser_verify': return '运行本地网页验收？'
    case 'browser': return '允许浏览器操作？'
    case 'desktop': return '允许操作此窗口？'
    default: return '允许运行？'
  }
})
</script>

<template>
  <div class="approval">
    <div><strong><Globe v-if="browserAccess || approval.kind === 'browser' || approval.kind === 'browser_verify'" /><Monitor v-else-if="approval.kind === 'desktop'" /><Terminal v-else />
      {{ t(title) }}</strong><code>{{ t(approval.command) }}</code>
      <details v-if="approval.original" class="tool-output original-command"><summary>{{ t('模型原命令') }}<ChevronDown aria-hidden="true" /></summary><code>{{ approval.original }}</code></details></div>
    <div class="actions">
      <button class="action outline" type="button" @click="emit('answer', false)">{{ t('拒绝') }}</button>
      <button class="action primary" type="button" @click="emit('answer', true)">{{ browserAccess ? t('仅本轮允许') : t('允许') }}</button>
    </div>
  </div>
</template>
