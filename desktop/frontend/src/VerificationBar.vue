<script setup lang="ts">
import { formatDate, t } from './i18n'
import { computed, ref } from 'vue'
import { ChevronRight, CircleCheck, FlaskConical, LoaderCircle, X } from '@lucide/vue'
import CopyButton from './CopyButton.vue'
import type { Verification } from './native'

const props = defineProps<{ status: Verification; disabled: boolean; error: string }>()
const emit = defineEmits<{ run: [background: boolean]; stop: []; configure: []; refresh: [] }>()
const dialog = ref<HTMLDialogElement>()
const labels: Record<string, string> = {
  pending: '未运行', running: '运行中', passed: '通过', failed: '失败', stale: '需重跑',
  cancelled: '已取消', timeout: '超时', error: '运行出错', blocked: '构建未通过',
}
const names: Record<string, string> = { quick: '快速检查', build: '构建', test: '测试', typecheck: '类型检查' }
const checkName = (id: string) => t(names[id] || id)
const tone = (status: string) => status === 'passed' ? 'success' : ['failed', 'timeout', 'error'].includes(status) ? 'failure' : 'muted'

const counts = computed(() => {
  const phases = ['passed', 'failed', 'error', 'timeout', 'stale', 'cancelled', 'blocked', 'pending']
  return phases.flatMap(status => {
    const count = props.status.checks.filter(check => check.status === status).length
    return count ? [t(labels[status]!) + ' ' + count] : []
  }).join(' · ')
})
const summary = computed(() => {
  if (props.status.running) {
    if (props.status.background && props.status.changed) return t('正在验证旧快照')
    const current = props.status.checks.find(check => check.status === 'running')
    if (current) {
      const running = t(props.status.background ? '后台运行{0}' : '正在运行{0}', checkName(current.id))
      const quick = props.status.checks.find(check => check.id === 'quick' && ['passed', 'failed', 'error', 'timeout'].includes(check.status))
      return quick ? t('快速检查{0}', t(labels[quick.status]!)) + ' · ' + running : running
    }
    return t(props.status.background ? '后台准备检查' : '正在准备检查')
  }
  if (props.status.changed) return t(props.status.checks.some(check => check.result) ? '工作区已变化 · 需重跑' : '工作区已变化')
  return counts.value || t('尚未配置')
})
</script>

<template>
  <section class="verification-bar" :aria-label="t('工作区验证')">
    <div class="verification-row">
      <button class="verification-detail" type="button" :disabled="!status.checks.length" :aria-label="t('查看验证详情')"
        :title="t('查看验证详情')" @click="dialog?.showModal()">
        <LoaderCircle v-if="status.running" class="spinning" /><FlaskConical v-else />
        <strong>{{ t('验证') }}</strong><span :title="summary">{{ summary }}</span><ChevronRight v-if="status.checks.length" class="verification-chevron" />
      </button>
      <button v-if="status.running" type="button" class="action outline" @click="emit('stop')">{{ t('停止') }}</button>
      <button v-else-if="status.changed" type="button" class="action outline" :disabled="disabled" @click="emit('refresh')">{{ t('刷新 Diff') }}</button>
      <button v-else-if="status.checks.length" type="button" class="action outline" :disabled="disabled" @click="emit('run', true)">{{ t('后台验证') }}</button>
      <button v-else type="button" class="action outline" :disabled="disabled" @click="emit('configure')">{{ t('配置检查') }}</button>
    </div>
    <p v-if="error" class="review-error failure" role="alert">{{ t(error) }}</p>
    <dialog ref="dialog" class="settings-dialog verification-dialog" aria-labelledby="verification-title"
      @keydown.ctrl.n.stop @keydown.ctrl.o.stop>
      <header>
        <h2 id="verification-title"><FlaskConical /> {{ t('验证详情') }}</h2>
        <button class="quiet-icon" type="button" :aria-label="t('关闭验证详情')" @click="dialog?.close()"><X /></button>
      </header>
      <article v-for="check in status.checks" :key="check.id" class="check-detail">
        <header><strong>{{ checkName(check.id) }}</strong><span :class="tone(check.status)">{{ t(labels[check.status] || check.status) }}</span></header>
        <code class="check-command">{{ check.command }}</code>
        <template v-if="check.result">
          <p v-if="check.command !== check.result.command" class="muted check-previous">{{ t('上次命令') }} <code>{{ check.result.command }}</code></p>
          <p class="check-meta muted">
            {{ check.status === 'stale' || check.status === 'running' ? t('上次运行 · ') : '' }}
            <CircleCheck v-if="check.status === 'passed'" />
            <span v-if="check.result.exitCode !== undefined">{{ t('退出码') }} {{ check.result.exitCode }}</span>
            <span>{{ check.result.durationMs < 1000 ? check.result.durationMs + ' ms' : (check.result.durationMs / 1000).toFixed(1) + ' s' }}</span>
            <span>{{ formatDate(check.result.finishedAt) }}</span>
          </p>
          <div class="check-log">
            <CopyButton v-if="check.result.output" :text="check.result.output" :label="t('复制检查日志')" />
            <pre>{{ check.result.output || t('命令没有输出。') }}</pre>
          </div>
        </template>
      </article>
      <div class="actions">
        <button v-if="status.checks.length && !status.changed" class="action outline" type="button" :disabled="status.running || disabled"
          @click="dialog?.close(); emit('run', false)">{{ t('在工作区运行') }}</button>
        <button class="action outline" type="button" :disabled="status.running || disabled" @click="dialog?.close(); emit('configure')">{{ t('编辑检查') }}</button>
        <button class="action outline" type="button" @click="dialog?.close()">{{ t('关闭') }}</button>
      </div>
    </dialog>
  </section>
</template>
