<script setup lang="ts">
import { computed } from 'vue'
import { ChevronDown } from '@lucide/vue'
import type { LessonDetail } from './native'
const props = defineProps<{ detail: LessonDetail; shell: boolean }>()
const outcomes: Record<string, string> = { succeeded: '成功', failed: '执行失败', denied: '已拒绝', interrupted: '已中断' }
const summary = computed(() => {
  const d = props.detail
  if (props.shell && d.lastOutcome) return `成功 ${d.succeeded} 次 · 最近一次${outcomes[d.lastOutcome]}`
  if (d.hinted) return `已选入 ${d.hinted} 轮提示`
  return '查看学习依据'
})
const when = (value: string) => new Date(value).toLocaleString()
</script>
<template>
  <details class="lesson-history">
    <summary><span>{{ summary }}</span><ChevronDown aria-hidden="true" /></summary>
    <dl>
      <dt>学习来源</dt><dd>{{ detail.sourceTitle || '来源对话不可用' }}<small>{{ when(detail.recordedAt) }}</small></dd>
      <template v-if="detail.failure"><dt>当时失败</dt><dd><code>{{ detail.failure }}</code></dd></template>
      <template v-if="detail.repair"><dt>验证通过</dt><dd><code>{{ detail.repair }}</code></dd></template>
      <template v-if="detail.hinted"><dt>选入提示</dt><dd>{{ detail.hinted }} 轮</dd></template>
      <template v-if="shell"><dt>使用记录</dt><dd>成功 {{ detail.succeeded }} · 失败 {{ detail.failed }} · 拒绝 {{ detail.denied }} · 中断 {{ detail.interrupted }}</dd></template>
      <template v-if="detail.lastAt"><dt>最近一次</dt><dd>{{ outcomes[detail.lastOutcome || ''] }} · {{ when(detail.lastAt) }}</dd></template>
      <template v-if="detail.original"><dt>模型原命令</dt><dd><code>{{ detail.original }}</code></dd></template>
      <template v-if="detail.command"><dt>修正命令</dt><dd><code>{{ detail.command }}</code></dd></template>
    </dl>
  </details>
</template>
<style scoped>
.lesson-history { margin-top: 4px; font-size: 11px; }
summary { display: inline-flex; align-items: center; gap: 4px; color: var(--muted); cursor: pointer; border-radius: 3px; }
summary:hover, details[open] summary { color: var(--text); }
summary svg { width: 12px; height: 12px; transition: rotate var(--motion) var(--ease); }
details[open] summary svg { rotate: 180deg; }
dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 6px 8px; margin: 7px 0 0; padding-top: 7px; border-top: 1px solid var(--line); }
dt { color: var(--muted); }
dd { margin: 0; overflow-wrap: anywhere; }
</style>
