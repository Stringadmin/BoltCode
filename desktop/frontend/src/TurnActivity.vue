<script setup lang="ts">
import { locale, t } from './i18n'
import { computed, ref, watch } from 'vue'
import { ChevronDown, CircleAlert, CircleCheck, CircleX, History, ListTree } from '@lucide/vue'
import CopyButton from './CopyButton.vue'
import MarkdownMessage from './MarkdownMessage.vue'
import type { Message, TurnTiming } from './native'

const props = defineProps<{ steps: Message[]; running: boolean; durationMs?: number; timing?: TurnTiming }>()
const rendered = ref(props.running)
const expandedOutputs = ref(new Set<number>())
watch(() => props.running, (running) => { if (running) rendered.value = true })

const failed = computed(() => props.steps.some(step => step.role === 'tool' && step.failed))
const toolSummary = computed(() => {
  let reads = 0, shellCalls = 0, shellSucceeded = 0
  for (const step of props.steps) {
    if (step.role !== 'tool') continue
    if (step.text === 'read_file' && !step.failed) reads++
    if (step.text === 'run_command' || step.text === 'get_diagnostics') {
      shellCalls++
      if (!step.failed) shellSucceeded++
    }
  }
  if (!reads && !shellCalls) return ''
  const shell = shellCalls ? t('终端成功 {0}/{1}', shellSucceeded, shellCalls) : t('未调用终端')
  return reads ? t('读取 {0} 次 · {1}', reads, shell) : shell
})
function formatTime(ms: number, compact = false) {
  if (compact && ms < 1000) return t('不到 1 秒')
  if (ms === 0) return t('不到 1 毫秒')
  if (ms < 1000) return t('{0} 毫秒', ms)
  if (!compact && ms < 60_000) return t('{0} 秒', (ms / 1000).toFixed(1))
  const seconds = Math.floor(ms / 1000)
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor(seconds / 60) % 60
  return [hours && t('{0} 小时', hours), minutes && t('{0} 分钟', minutes), t('{0} 秒', seconds % 60)].filter(Boolean).join(' ')
}

const timingRows = computed(() => {
  const timing = props.timing
  if (!timing) return []
  return [
    { id: 'preparation', label: '工作区准备', ms: timing.preparationMs },
    { id: 'model', label: '模型请求', ms: timing.modelMs },
    { id: 'tools', label: '工具阶段', ms: timing.toolsMs },
    { id: 'approval', label: '等待授权', ms: timing.approvalMs || 0 },
    { id: 'context', label: '上下文整理', ms: timing.contextMs || 0 },
    { id: 'other', label: '其他耗时', ms: timing.otherMs || 0 },
  ].filter(row => row.ms > 0 || row.id === 'preparation' || row.id === 'model' && timing.modelRounds > 0)
})

const slowTools = computed(() => props.steps.flatMap((step, index) =>
  step.role === 'tool' && (step.durationMs ?? 0) >= 100 ? [{ step, index, ms: step.durationMs! }] : [])
  .sort((left, right) => right.ms - left.ms).slice(0, 3))

const repeatedCommands = computed(() => {
  const distinct = new Set<string>()
  let repeats = 0
  for (const step of props.steps) {
    if (step.role !== 'tool' || step.text !== 'run_command' || !step.detail) continue
    if (distinct.has(step.detail)) repeats++
    distinct.add(step.detail)
  }
  return repeats
})

const activityNames: Record<string, string> = {
  read_file: '读取文件', list_files: '浏览目录', search_code: '搜索代码', glob: '查找文件',
  write_file: '写入文件', edit_file: '修改文件', multi_edit: '批量修改',
  read_go_function: '定位 Go 函数', edit_go_function: '修改 Go 函数',
  delete_file: '删除文件', rename_file: '重命名文件', run_command: '执行命令',
  get_diagnostics: '运行诊断', git_diff: '查看差异', git_status: '查看 Git 状态',
  git_commit: '提交改动', todo_write: '更新计划', update_memory: '更新项目记忆',
  project_preview: '项目预览', web_fetch: '读取网页', browser_navigate: '打开网页', browser_read: '查看浏览器', browser_click: '点击网页', browser_type: '填写网页', browser_verify: '网页验收',
  desktop_read: '查看窗口', desktop_click: '点击窗口控件', desktop_type: '填写窗口控件',
}

function showSteps(event: Event) {
  rendered.value = (event.currentTarget as HTMLDetailsElement).open
  if (!rendered.value) expandedOutputs.value.clear()
}

function showOutput(event: Event, index: number) {
  if ((event.currentTarget as HTMLDetailsElement).open) expandedOutputs.value.add(index)
  else expandedOutputs.value.delete(index)
}
</script>

<template>
  <details class="turn-process" :open="running" @toggle="showSteps">
    <summary>
      <ListTree aria-hidden="true" />
      <span class="process-label">{{ t('执行过程') }}</span>
      <span v-if="toolSummary" class="process-evidence" :title="toolSummary + '\n' + t('按本轮工具记录统计，终端调用含命令和诊断')">{{ toolSummary }}</span>
      <span v-if="durationMs !== undefined" class="process-elapsed">{{ t('用时') }} {{ formatTime(durationMs, true) }}</span>
      <CircleAlert v-if="failed" class="failure" :aria-label="t('有步骤失败')" />
      <ChevronDown class="activity-chevron" aria-hidden="true" />
    </summary>
    <section v-if="rendered && timing" class="turn-timing" :aria-label="t('耗时分布')">
      <div class="timing-track" aria-hidden="true">
        <i v-for="row in timingRows.filter(item => item.ms > 0)" :key="row.id" :data-phase="row.id" :style="{ flexGrow: row.ms }"></i>
      </div>
      <dl class="timing-breakdown">
        <div v-for="row in timingRows" :key="row.id" :data-phase="row.id">
          <dt>{{ t(row.label) }}</dt><dd>{{ formatTime(row.ms) }}</dd>
        </div>
      </dl>
      <p v-if="timing.modelRounds || repeatedCommands" class="timing-notes">
        <span v-if="timing.modelRounds">{{ t('模型请求 {0} 轮', timing.modelRounds) }}</span>
        <span v-if="timing.firstTextMs !== undefined" :title="t('从产生首段文字的模型请求开始计时。')">{{ t('首字等待 {0}', formatTime(timing.firstTextMs)) }}</span>
        <span v-if="repeatedCommands" :title="t('按相同命令文本统计，也包含改动后重新验证。')">{{ t('命令重复提交 {0} 次', repeatedCommands) }}</span>
      </p>
      <div v-if="slowTools.length" class="timing-slowest">
        <strong>{{ t('最慢的工具步骤') }}</strong>
        <ol>
          <li v-for="item in slowTools" :key="item.index">
            <span>{{ t(activityNames[item.step.text] || item.step.text) }}</span>
            <code v-if="item.step.detail" :title="item.step.detail">{{ item.step.detail }}</code>
            <span>{{ formatTime(item.ms) }}</span>
          </li>
        </ol>
      </div>
    </section>
    <ol v-if="rendered && steps.length" class="process-steps">
      <li v-for="(step, index) in steps" :key="index" v-memo="[step, expandedOutputs.has(index), locale]">
        <div v-if="step.role === 'assistant'" class="process-note"><MarkdownMessage :text="step.text" /></div>
        <div v-else class="process-tool">
          <CircleX v-if="step.failed" class="failure" :aria-label="t('失败')" />
          <CircleCheck v-else class="success" :aria-label="t('成功')" />
          <span>{{ t(activityNames[step.text] || step.text) }}</span>
          <span v-if="step.durationMs !== undefined" class="tool-step-duration">{{ formatTime(step.durationMs) }}</span>
          <span v-if="step.recovery?.outcome" class="turn-rules"><History /> {{ t(step.recovery.outcome === 'succeeded' ? '工具经验已应用' : '已匹配工具经验') }}</span>
          <span v-else-if="step.recovery?.from" class="turn-rules"><History /> {{ t('本轮已纠错') }}</span>
          <code v-if="step.detail">{{ step.detail }}</code>
          <details v-if="step.recovery?.original" class="original-command">
            <summary>{{ t('模型原命令') }}<ChevronDown /></summary>
            <code>{{ step.recovery.original }}</code>
          </details>
          <details v-if="step.output" class="tool-output" @toggle="showOutput($event, index)">
            <summary>{{ t('输出') }}<ChevronDown /></summary>
            <div v-if="expandedOutputs.has(index)" class="tool-output-body">
              <CopyButton :text="step.output" :label="t('复制命令输出')" />
              <pre>{{ step.output }}</pre>
            </div>
          </details>
        </div>
      </li>
    </ol>
  </details>
</template>
