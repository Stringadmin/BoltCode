<script setup lang="ts">
import { t } from './i18n'
import { computed, ref, watch } from 'vue'
import { GitCompareArrows, LoaderCircle, X } from '@lucide/vue'
import CopyButton from './CopyButton.vue'
import { native, type RepairView } from './native'

const props = defineProps<{ chatId: string; checkRunId: string; busy: boolean; archived: boolean }>()
const emit = defineEmits<{ configure: [] }>()
const dialog = ref<HTMLDialogElement>()
const view = ref<RepairView>()
const selected = ref('')
const expected = ref('')
const loading = ref(false)
const working = ref(false)
const stopping = ref(false)
const error = ref('')
let requestVersion = 0

const labels: Record<string, string> = {
  passed: '通过', failed: '失败', timeout: '超时', error: '执行错误', cancelled: '已取消',
}
const evidence = computed(() => view.value?.evidence)
const showSavedCommands = computed(() => !!evidence.value && (props.archived ||
  evidence.value.command !== view.value?.command || (evidence.value.build || '') !== (view.value?.build || '')))
const runningHere = computed(() => view.value?.running === selected.value && !!selected.value)
const canStart = computed(() => !!selected.value && !props.archived && !props.busy && !view.value?.running && !working.value && !loading.value)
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

function show(turnId = '') {
  view.value = undefined
  selected.value = turnId
  expected.value = ''
  if (!dialog.value?.open) dialog.value?.showModal()
  void load(turnId, true)
}

async function run(replay: boolean) {
  if (!canStart.value) return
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
  if (!runningHere.value || stopping.value) return
  stopping.value = true
  try {
    await native('StopChecks', props.chatId)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    stopping.value = false
  }
}

watch(() => props.checkRunId, () => { if (dialog.value?.open) void load() })
defineExpose({ show })
</script>

<template>
  <dialog ref="dialog" class="settings-dialog repair-dialog" aria-labelledby="repair-title" @keydown.ctrl.n.stop @keydown.ctrl.o.stop>
    <header>
      <h2 id="repair-title"><GitCompareArrows /> {{ t('修复对照') }}</h2>
      <button class="quiet-icon" type="button" :aria-label="t('关闭修复对照')" @click="dialog?.close()"><X /></button>
    </header>
    <p v-if="error" class="failure" role="alert">{{ error }}</p>
    <p v-if="loading && !view" class="busy-label muted"><LoaderCircle class="spinning" /> {{ t('正在读取检查点…') }}</p>
    <button v-else-if="error && !view" class="action outline" type="button" @click="load(selected, true)">{{ t('重试加载') }}</button>
    <p v-else-if="view && !view.turns.length" class="muted">{{ t('完成一次有文件改动的构建后，即可对照。') }}</p>
    <template v-else-if="view">
      <label>{{ t('构建回合') }}
        <select v-model="selected" :disabled="working" @change="load(selected, true)">
          <option v-for="turn in view.turns" :key="turn.id" :value="turn.id">{{ t(turn.title) }}</option>
        </select>
      </label>
      <div v-if="view.command && !archived" class="repair-command">
        <small class="muted">{{ t('分别在本轮的改前、改后快照运行') }}</small><code>{{ view.command }}</code>
        <small v-if="view.build" class="muted">{{ t('两侧先执行构建命令') }}</small><code v-if="view.build">{{ view.build }}</code>
      </div>
      <p v-else-if="!archived" class="muted">{{ t('在项目设置里填写一条能在两个快照上运行的测试命令。') }}</p>
      <label v-if="view.command && !archived">{{ t('预期失败关键字（可选）') }}
        <input v-model="expected" maxlength="240" :placeholder="t('例如测试名或断言报错')" :disabled="working || runningHere || loading">
      </label>
      <p v-if="view.running" class="busy-label muted" role="status"><LoaderCircle class="spinning" />
        {{ runningHere ? t('正在运行本轮对照…') : t('另一回合的对照正在运行') }}
      </p>
      <section v-if="evidence && evidence.turnId === selected" class="repair-evidence" :aria-label="t('修复对照证据')" :aria-busy="loading || runningHere">
        <header><strong :class="evidence.status === 'confirmed' ? 'success' : ''">{{ t(evidence.summary) }}</strong></header>
        <div v-if="showSavedCommands || evidence.expectedFailure" class="repair-command">
          <template v-if="showSavedCommands">
            <small class="muted">{{ t('上次对照命令') }}</small><code>{{ evidence.command }}</code>
            <small v-if="evidence.build" class="muted">{{ t('上次准备命令') }}</small><code v-if="evidence.build">{{ evidence.build }}</code>
          </template>
          <small v-if="evidence.expectedFailure" class="muted">{{ t('预期失败 ·') }} {{ evidence.expectedFailure }}</small>
        </div>
        <div class="repair-sides">
          <article v-for="side in sides" :key="side.title" class="check-detail">
            <header><strong>{{ t(side.title) }}</strong><code :title="side.data.tree">{{ side.data.tree.slice(0, 12) }}</code></header>
            <p v-if="side.data.error" class="failure">{{ t(side.data.error) }}</p>
            <p v-else-if="!side.data.test" class="muted">{{ t('测试未运行') }}</p>
            <template v-for="step in [{ title: '准备', result: side.data.preparation }, { title: '测试', result: side.data.test }]" :key="step.title">
              <details v-if="step.result" class="repair-step" :open="step.title === '测试' || step.result.status !== 'passed'">
                <summary>{{ t(step.title) }} · {{ t(labels[step.result.status] || step.result.status) }}<span v-if="step.result.exitCode !== undefined"> {{ t('· 退出码') }} {{ step.result.exitCode }}</span></summary>
                <div class="check-log">
                  <CopyButton v-if="step.result.output" :text="step.result.output" :label="t('复制对照日志')" />
                  <pre>{{ step.result.output || t('命令没有输出。') }}</pre>
                </div>
              </details>
            </template>
          </article>
        </div>
      </section>
      <div class="actions">
        <button v-if="runningHere" class="action outline" type="button" :disabled="stopping" @click="stop">{{ stopping ? t('正在停止…') : t('停止本轮对照') }}</button>
        <template v-else-if="!archived">
          <button v-if="!view.command" class="action outline" type="button" :disabled="busy" @click="dialog?.close(); emit('configure')">{{ t('配置检查') }}</button>
          <button v-if="evidence?.turnId === selected" class="action outline" type="button" :disabled="!canStart" @click="run(true)">{{ t('按原配置复跑') }}</button>
          <button v-if="view.command" class="action primary" type="button" :disabled="!canStart" @click="run(false)">
            {{ evidence?.turnId === selected ? t('按当前配置运行') : t('运行对照') }}
          </button>
        </template>
      </div>
    </template>
  </dialog>
</template>
