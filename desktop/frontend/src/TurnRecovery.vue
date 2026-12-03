<script setup lang="ts">
import { computed } from 'vue'
import { CircleAlert, Pause, Play, Settings2 } from '@lucide/vue'
import { t } from './i18n'
import { modelProblem } from './modelProblems'
import type { Message } from './native'

const props = defineProps<{ state: 'failed' | 'interrupted'; failure?: Message; disabled: boolean; recovered?: boolean }>()
const emit = defineEmits<{ resume: []; models: [] }>()
const problem = computed(() => modelProblem(props.failure?.errorKind))
</script>

<template>
  <section class="turn-recovery-card" :aria-label="t('任务恢复')">
    <div class="recovery-heading">
      <CircleAlert v-if="state === 'failed'" class="failure" aria-hidden="true" /><Pause v-else aria-hidden="true" />
      <strong>{{ problem?.title || t(state === 'failed' ? '上次执行失败' : recovered ? '任务意外中断' : '任务已停止') }}</strong>
    </div>
    <p class="muted">{{ problem?.hint || t('继续时会先核对当前工作区，再接着处理。') }}</p>
    <details v-if="failure?.text" class="recovery-detail">
      <summary>{{ t('查看错误详情') }}</summary>
      <pre>{{ failure.text }}</pre>
    </details>
    <div class="actions">
      <button v-if="problem?.settings" class="action outline" type="button" :disabled="disabled" @click="emit('models')">
        <Settings2 /> {{ t('检查模型设置') }}
      </button>
      <button class="action outline" type="button" :disabled="disabled" @click="emit('resume')"><Play /> {{ t('继续任务') }}</button>
    </div>
  </section>
</template>
