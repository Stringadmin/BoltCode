<script setup lang="ts">
import { t } from './i18n'
import { computed, ref } from 'vue'
import { ClipboardCheck, RotateCcw } from '@lucide/vue'
import BrowserScreenshot from './BrowserScreenshot.vue'
import { native, type BrowserCheck } from './native'

const props = defineProps<{ check: BrowserCheck; chatId: string; disabled: boolean }>()
const emit = defineEmits<{ error: [cause: unknown] }>()
const running = ref(false)
const expanded = ref(false)
const statusLabels = { passed: '通过', failed: '未通过', error: '执行异常' }
const actionLabels = { open: '打开页面', fill: '填写', click: '点击', reload: '刷新', assert_value: '检查输入值', assert_text: '检查页面文字' }
const tone = { passed: 'success', failed: 'failure', error: 'failure' }
const results = computed(() => {
  const checks = [{ label: '首次', result: props.check.first }]
  if (props.check.latest) checks.push({ label: '最近复跑', result: props.check.latest })
  return checks
})
const steps = computed(() => [{ action: 'open' as const, selector: '', value: '' }, ...props.check.steps])

async function rerun() {
  if (props.disabled || running.value) return
  running.value = true
  try {
    await native('RerunBrowserCheck', props.chatId, props.check.id)
  } catch (cause) {
    emit('error', cause)
  } finally {
    running.value = false
  }
}
</script>

<template>
  <section class="turn-result browser-check" :aria-label="t('网页验收')">
    <div class="turn-result-heading">
      <ClipboardCheck /><strong>{{ t('网页验收') }}</strong>
      <span v-for="{ label, result } in results" :key="label" :class="tone[result.status]" :data-status="result.status">
        {{ t('{0}{1}', t(label), t(statusLabels[result.status])) }}
      </span>
      <button class="action outline" type="button" :disabled="disabled || running" @click="rerun">
        <RotateCcw /> {{ running ? t('复跑中…') : t('复跑') }}
      </button>
    </div>
    <span class="browser-check-url">{{ check.url }}</span>
    <details class="browser-check-details" @toggle.self="expanded = ($event.currentTarget as HTMLDetailsElement).open">
      <summary>{{ t('步骤与证据') }}</summary>
      <section v-for="{ label, result } in results" :key="label">
        <strong>{{ t(label) }}</strong>
        <p v-if="result.error" class="failure">{{ t(result.error) }}</p>
        <BrowserScreenshot v-if="expanded && result.screenshot" :key="result.screenshot" :chat-id="chatId" :check-id="check.id" :image-id="result.screenshot" :label="t(label)" />
        <p v-if="result.captureError" class="muted">{{ t(result.captureError) }}</p>
        <ol>
          <li v-for="(step, index) in steps" :key="index">
            <span :class="result.steps?.[index] ? tone[result.steps[index]!.status] : 'muted'">
              {{ result.steps?.[index] ? t(statusLabels[result.steps[index]!.status]) : t('未执行') }}
            </span>
            <span>{{ t(actionLabels[step.action]) }}</span>
            <code v-if="step.selector">{{ step.selector }}</code>
            <span v-if="step.action.startsWith('assert_')">{{ t('预期') }} <code>{{ JSON.stringify(step.value ?? '') }}</code></span>
            <span v-else-if="step.action === 'fill'">{{ t('输入') }} <code>{{ JSON.stringify(step.value ?? '') }}</code></span>
            <span v-if="step.action.startsWith('assert_') && result.steps?.[index] && result.steps[index]!.status !== 'error'">
              {{ t('实际') }} <code>{{ JSON.stringify(result.steps[index]!.detail ?? '') }}</code>
            </span>
            <span v-else-if="result.steps?.[index]?.detail">{{ result.steps[index]!.detail }}</span>
          </li>
        </ol>
      </section>
    </details>
  </section>
</template>
