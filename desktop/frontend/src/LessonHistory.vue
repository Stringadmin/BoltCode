<script setup lang="ts">
import { formatDate, t } from './i18n'
import { computed } from 'vue'
import { ChevronDown } from '@lucide/vue'
import type { LessonDetail } from './native'
const props = defineProps<{ detail: LessonDetail; shell: boolean }>()
const outcomes: Record<string, string> = { succeeded: '成功', failed: '执行失败', denied: '已拒绝', interrupted: '已中断' }
const summary = computed(() => {
  const d = props.detail
  if (props.shell && d.lastOutcome) return t('成功 {0} 次 · 最近一次{1}', d.succeeded, t(outcomes[d.lastOutcome] || d.lastOutcome))
  if (d.hinted) return t('已选入 {0} 轮提示', d.hinted)
  return t('查看学习依据')
})
</script>
<template>
  <details class="lesson-history">
    <summary><span>{{ summary }}</span><ChevronDown aria-hidden="true" /></summary>
    <dl>
      <dt>{{ t('学习来源') }}</dt><dd>{{ detail.sourceTitle || t('来源对话不可用') }}<small>{{ when(detail.recordedAt) }}</small></dd>
      <template v-if="detail.failure"><dt>{{ t('当时失败') }}</dt><dd><code>{{ detail.failure }}</code></dd></template>
      <template v-if="detail.repair"><dt>{{ t('验证通过') }}</dt><dd><code>{{ detail.repair }}</code></dd></template>
      <template v-if="detail.hinted"><dt>{{ t('选入提示') }}</dt><dd>{{ detail.hinted }} {{ t('轮') }}</dd></template>
      <template v-if="shell"><dt>{{ t('使用记录') }}</dt><dd>{{ t('成功') }} {{ detail.succeeded }} {{ t('· 失败') }} {{ detail.failed }} {{ t('· 拒绝') }} {{ detail.denied }} {{ t('· 中断') }} {{ detail.interrupted }}</dd></template>
      <template v-if="detail.lastAt"><dt>{{ t('最近一次') }}</dt><dd>{{ t(outcomes[detail.lastOutcome || ''] || '') }} · {{ formatDate(detail.lastAt) }}</dd></template>
      <template v-if="detail.original"><dt>{{ t('模型原命令') }}</dt><dd><code>{{ detail.original }}</code></dd></template>
      <template v-if="detail.command"><dt>{{ t('修正命令') }}</dt><dd><code>{{ detail.command }}</code></dd></template>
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
