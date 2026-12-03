<script setup lang="ts">
import { computed } from 'vue'
import { CircleAlert, ListOrdered, Paperclip, Pause, Play, Settings2 } from '@lucide/vue'
import { t } from './i18n'
import { modelProblem } from './modelProblems'
import type { Message } from './native'

const props = defineProps<{
  state: 'failed' | 'interrupted'; failure?: Message; disabled: boolean; recovered?: boolean
  pendingTools?: number; resumeAttachments?: number; hasQueue: boolean; queueEditing: boolean
}>()
const emit = defineEmits<{ resume: [sendQueue: boolean]; models: [] }>()
const problem = computed(() => modelProblem(props.failure?.errorKind))
</script>

<template>
  <section class="turn-recovery-card" :aria-label="t('任务恢复')">
    <div class="recovery-heading">
      <CircleAlert v-if="state === 'failed'" class="failure" aria-hidden="true" /><Pause v-else aria-hidden="true" />
      <strong>{{ problem?.title || t(state === 'failed' ? '上次执行失败' : recovered ? '任务意外中断' : '任务已停止') }}</strong>
    </div>
    <p v-if="pendingTools" class="muted">{{ t('已保留已完成的操作记录。继续时会先核对 {0} 项结果待确认的操作。', pendingTools) }}</p>
    <p v-else class="muted">{{ problem?.hint || t('继续时会先核对当前工作区，再接着处理。') }}</p>
    <span v-if="resumeAttachments" class="turn-rules"><Paperclip /> {{ t('已保留 {0} 个原始附件', resumeAttachments) }}</span>
    <details v-if="failure?.text" class="recovery-detail">
      <summary>{{ t('查看错误详情') }}</summary>
      <pre>{{ failure.text }}</pre>
    </details>
    <div class="actions">
      <button v-if="problem?.settings" class="action outline" type="button" :disabled="disabled" @click="emit('models')">
        <Settings2 /> {{ t('检查模型设置') }}
      </button>
      <button class="action outline" type="button" :disabled="disabled" @click="emit('resume', false)"><Play /> {{ t('继续任务') }}</button>
      <button v-if="hasQueue" class="action outline" type="button" :disabled="disabled || queueEditing"
        :title="t('任务完成后按顺序发送，若再次失败则暂停。')" @click="emit('resume', true)"><ListOrdered /> {{ t('继续后发送队列') }}</button>
    </div>
  </section>
</template>
