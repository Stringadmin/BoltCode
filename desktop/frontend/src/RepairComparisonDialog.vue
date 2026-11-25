<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { GitCompareArrows, LoaderCircle, X } from '@lucide/vue'
import CopyButton from './CopyButton.vue'
import { native, type RepairView } from './native'

const props = defineProps<{ chatId: string; checkRunId: string; busy: boolean }>()
const emit = defineEmits<{ configure: [] }>()
const dialog = ref<HTMLDialogElement>()
const view = ref<RepairView>()
const selected = ref('')
const expected = ref('')
const loading = ref(false)
const working = ref(false)
const error = ref('')
let requestVersion = 0

const labels: Record<string, string> = {
  passed: '通过', failed: '失败', timeout: '超时', error: '执行错误', cancelled: '已取消',
}
const evidence = computed(() => view.value?.evidence)
const sides = computed(() => evidence.value ? [
  { title: '改前', data: evidence.value.before }, { title: '改后', data: evidence.value.after },
] : [])

async function load(turn = selected.value, hydrate = false) {
  const request = ++requestVersion
  loading.value = true
  error.value = ''
  try {
    const next = await native<RepairView>('ReadRepairComparison', props.chatId, turn)
    if (request !== requestVersion || !dialog.value?.open) return
    view.value = next
    selected.value = next.selected
    if (hydrate) expected.value = next.evidence?.expectedFailure || ''
  } catch (cause) {
    if (request === requestVersion) error.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    if (request === requestVersion) loading.value = false
  }
}

function show() {
  view.value = undefined
  selected.value = ''
  expected.value = ''
  if (!dialog.value?.open) dialog.value?.showModal()
  void load('', true)
}

async function run(replay: boolean) {
  if (!selected.value || props.busy || working.value || loading.value) return
  working.value = true
  error.value = ''
  try {
    await native('StartRepairComparison', props.chatId, selected.value, replay ? '' : expected.value, replay)
    await load()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    working.value = false
  }
}

async function stop() {
  try {
    await native('StopChecks', props.chatId)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : String(cause)
  }
}

watch(() => props.checkRunId, () => { if (dialog.value?.open) void load() })
defineExpose({ show })
</script>

<template>
  <dialog ref="dialog" class="settings-dialog repair-dialog" aria-labelledby="repair-title" @keydown.ctrl.n.stop @keydown.ctrl.o.stop>
    <header>
      <h2 id="repair-title"><GitCompareArrows /> 修复对照</h2>
      <button class="quiet-icon" type="button" aria-label="关闭修复对照" @click="dialog?.close()"><X /></button>
    </header>
    <p v-if="error" class="failure" role="alert">{{ error }}</p>
    <p v-if="loading && !view" class="busy-label muted"><LoaderCircle class="spinning" /> 正在读取检查点…</p>
    <p v-else-if="view && !view.turns.length" class="muted">完成一次有文件改动的构建后，即可对照。</p>
    <template v-else-if="view">
      <label>构建回合
        <select v-model="selected" :disabled="working || !!view.running" @change="load(selected, true)">
          <option v-for="turn in view.turns" :key="turn.id" :value="turn.id">{{ turn.title }}</option>
        </select>
      </label>
      <div v-if="view.command" class="repair-command">
        <small class="muted">当前测试命令</small><code>{{ view.command }}</code>
        <small v-if="view.build" class="muted">两侧先执行构建命令</small><code v-if="view.build">{{ view.build }}</code>
      </div>
      <p v-else class="muted">在项目设置里填写一条可在改前、改后运行的测试命令。</p>
      <label v-if="view.command">预期失败关键字（可选）
        <input v-model="expected" maxlength="240" placeholder="例如某条预期失败的断言" :disabled="working || !!view.running">
      </label>
      <p v-if="view.running" class="busy-label muted" role="status"><LoaderCircle class="spinning" /> 后台正在运行改前、改后测试…</p>
      <section v-if="evidence" class="repair-evidence" aria-label="修复对照证据" :aria-busy="loading">
        <header><strong :class="evidence.status === 'confirmed' ? 'success' : ''">{{ evidence.summary }}</strong></header>
        <div class="repair-command">
          <code>{{ evidence.command }}</code>
          <small v-if="evidence.build" class="muted">准备命令 · <code>{{ evidence.build }}</code></small>
          <small v-if="evidence.expectedFailure" class="muted">预期失败 · {{ evidence.expectedFailure }}</small>
        </div>
        <div class="repair-sides">
          <article v-for="side in sides" :key="side.title" class="check-detail">
            <header><strong>{{ side.title }}</strong><code :title="side.data.tree">{{ side.data.tree.slice(0, 12) }}</code></header>
            <p v-if="side.data.error" class="failure">{{ side.data.error }}</p>
            <p v-else-if="!side.data.test" class="muted">测试未运行</p>
            <template v-for="step in [{ title: '准备', result: side.data.preparation }, { title: '测试', result: side.data.test }]" :key="step.title">
              <details v-if="step.result" class="repair-step" :open="step.title === '测试'">
                <summary>{{ step.title }} · {{ labels[step.result.status] || step.result.status }}<span v-if="step.result.exitCode !== undefined"> · 退出码 {{ step.result.exitCode }}</span></summary>
                <div class="check-log">
                  <CopyButton v-if="step.result.output" :text="step.result.output" label="复制对照日志" />
                  <pre>{{ step.result.output || '命令没有输出。' }}</pre>
                </div>
              </details>
            </template>
          </article>
        </div>
      </section>
      <div class="actions">
        <button v-if="view.running" class="action outline" type="button" @click="stop">停止对照</button>
        <template v-else>
          <button v-if="!view.command" class="action outline" type="button" :disabled="busy" @click="dialog?.close(); emit('configure')">配置检查</button>
          <button v-if="evidence" class="action outline" type="button" :disabled="busy || loading || working" @click="run(true)">复跑这份证据</button>
          <button v-if="view.command" class="action primary" type="button" :disabled="busy || loading || working" @click="run(false)">运行对照</button>
        </template>
      </div>
    </template>
  </dialog>
</template>
