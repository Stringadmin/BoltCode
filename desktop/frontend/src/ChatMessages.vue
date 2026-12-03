<script setup lang="ts">
import { t } from './i18n'
import { computed } from 'vue'
import { ChevronDown, CircleCheck, FileCode2, FileText, Files, FlaskConical, History, LoaderCircle, Paperclip, RotateCcw } from '@lucide/vue'
import CopyButton from './CopyButton.vue'
import BrowserCheckCard from './BrowserCheckCard.vue'
import MarkdownMessage from './MarkdownMessage.vue'
import TurnActivity from './TurnActivity.vue'
import TurnPlan from './TurnPlan.vue'
import TurnRecovery from './TurnRecovery.vue'
import WorkspaceMemoryList from './WorkspaceMemoryList.vue'
import type { BrowserCheck, ChatSearchHit, Message, RepairTurnStatus } from './native'

const props = defineProps<{
  chatId: string; messages: Message[]; running: boolean; streaming: string; canUndo: boolean; canReplay: boolean
  repairTurns?: Record<string, RepairTurnStatus>; repairRunning?: string; readOnly: boolean
  recoveryState?: 'failed' | 'interrupted'; resumeAttachments?: number; canResume: boolean; hasQueue: boolean; queueEditing: boolean
  located?: ChatSearchHit
}>()
const emit = defineEmits<{ undo: [turnId: string]; review: [event: MouseEvent]; repair: [turnId: string]; error: [cause: unknown]; resume: [sendQueue: boolean]; models: [] }>()

function resultTitle(result: NonNullable<Message['turnResult']>) {
  if (result.status === 'failed') return '构建失败'
  if (result.status !== 'done') return '构建已停止'
  if (result.failed || result.webFailed || result.webErrors || (result.webRequestErrors && !result.webPassed)) return '构建结束 · 验收待处理'
  return '构建完成'
}

const turns = computed(() => {
  const history: { key: number; user?: Message; records: Message[] }[] = []
  for (const [index, message] of props.messages.entries()) {
    if (message.role === 'user') {
      history.push({ key: index, user: message, records: [] })
    } else {
      if (!history.length) history.push({ key: index, records: [] })
      history.at(-1)!.records.push(message)
    }
  }
  return history.map(({ key, user, records }, index) => {
    // Older transcripts only recorded message roles. A tool result anchors
    // previous assistant text to the process even without the progress flag.
    const lastTool = records.findLastIndex(message => message.role === 'tool')
    const steps: Message[] = []
    const replies: string[] = []
    const errors: Message[] = []
    const browserChecks: BrowserCheck[] = []
    for (const [index, message] of records.entries()) {
      if (message.browserCheck) browserChecks.push(message.browserCheck)
      else if (message.role === 'error') errors.push(message)
      else if (message.role === 'tool') steps.push(message)
      else if (message.text.trim()) {
        if (message.progress || index < lastTool) steps.push(message)
        else replies.push(message.text)
      }
    }
    const showUndo = user?.undoable && user.turnId && props.canUndo
    const repair = user?.turnId ? props.repairTurns?.[user.turnId] : undefined
    const verifying = !!user?.turnId && user.turnId === props.repairRunning
    const showUserDetails = user && (!user.continuation || user.projectRules?.length || user.workspaceMemory || user.undone || showUndo)
    return { key, user, result: user?.turnResult, repair, verifying, steps, reply: replies.join('\n\n'), errors, browserChecks, showUndo, showUserDetails, latest: index === history.length - 1 }
  }).filter(turn => !turn.user?.continuation || turn.showUserDetails || turn.result || turn.repair || turn.user?.plan?.length || turn.user?.recovered ||
    turn.steps.length || turn.user?.timing || turn.reply || turn.errors.length || turn.browserChecks.length || (turn.latest && props.recoveryState))
})

</script>

<template>
  <div class="message-stack">
    <div v-for="turn in turns" :key="turn.key" class="message transcript-turn" :data-turn-index="turn.key">
      <div v-if="turn.user && turn.showUserDetails" class="user-turn">
        <div v-if="!turn.user.continuation" class="user-message" data-search-kind="user" tabindex="-1"
          :class="{ 'search-located': located?.turn === turn.key && located.kind === 'user' }">
          <p>{{ turn.user.text }}</p>
          <ul v-if="turn.user.references?.length" class="reference-chips" :aria-label="t('引用的文件')">
            <li v-for="path in turn.user.references" :key="path" :title="path"><FileCode2 /><span>{{ path }}</span></li>
          </ul>
          <ul v-if="turn.user.attachments?.length" class="reference-chips" :aria-label="t('附件')">
            <li v-for="file in turn.user.attachments" :key="file.id" :title="file.name"><Paperclip /><span>{{ file.name }}</span></li>
          </ul>
        </div>
        <span v-if="turn.user.projectRules?.length" class="turn-rules" :title="t('本轮项目规则 · ') + turn.user.projectRules.join(', ')">
          <FileText /> {{ turn.user.projectRules.join(' · ') }}
        </span>
        <details v-if="turn.user.workspaceMemory" class="turn-memory">
          <summary class="turn-rules"><History /> {{ t('本轮记忆') }} <ChevronDown class="memory-chevron" /></summary>
          <WorkspaceMemoryList :memory="turn.user.workspaceMemory" turn />
        </details>
        <span v-if="turn.user.undone" class="undo-trigger muted"><CircleCheck /> {{ t('已撤回改动') }}</span>
        <button v-else-if="turn.showUndo && turn.user.turnId && !turn.user.turnResult" class="undo-trigger" type="button" @click="emit('undo', turn.user.turnId)">
          <RotateCcw /> {{ t('撤回本轮改动') }}
        </button>
      </div>
      <p v-if="turn.user?.recovered && !(turn.latest && recoveryState)" class="turn-recovery">{{ t('上次运行意外中断，继续前会核对工作区。') }}</p>
      <TurnPlan v-if="turn.user?.plan?.length" :steps="turn.user.plan"
        :running="running && turn.latest && turn.user.durationMs === undefined" />
      <TurnActivity v-if="turn.steps.length || turn.user?.timing" :steps="turn.steps" :duration-ms="turn.user?.durationMs" :timing="turn.user?.timing"
        :running="running && turn.latest && turn.user?.durationMs === undefined" />
      <div v-if="turn.reply" class="agent-message" data-search-kind="reply" tabindex="-1"
        :class="{ 'search-located': located?.turn === turn.key && located.kind === 'reply' }">
        <header class="response-heading">
          <img class="agent-mark" src="/icon.png" alt=""><strong>BoltCode</strong>
          <div class="response-actions"><CopyButton :text="turn.reply" :label="t('复制回复')" /></div>
        </header>
        <div class="agent-response">
          <MarkdownMessage :text="turn.reply" />
        </div>
      </div>
      <TurnRecovery v-if="turn.latest && recoveryState" :state="recoveryState" :failure="turn.errors.at(-1)" :recovered="turn.user?.recovered"
        :pending-tools="turn.user?.pendingTools" :resume-attachments="resumeAttachments" :has-queue="hasQueue" :queue-editing="queueEditing"
        :disabled="!canResume" @resume="emit('resume', $event)" @models="emit('models')" />
      <template v-else>
        <p v-for="(error, errorIndex) in turn.errors" :key="errorIndex" class="failure message-error" role="status">{{ t(error.text) }}</p>
      </template>
      <BrowserCheckCard v-for="check in turn.browserChecks" :key="check.id" :check="check" :chat-id="chatId"
        :disabled="!canReplay" @error="emit('error', $event)" />
      <section v-if="turn.result || turn.repair" class="turn-result" :aria-label="t('本轮结果')">
        <div v-if="turn.result" class="turn-result-heading"><Files /><strong>{{ t(resultTitle(turn.result)) }}</strong>
          <span>{{ t(turn.result.folder ? '文件工具记录 {0} 个文件' : '改动 {0} 个文件', turn.result.files) }}</span></div>
        <div v-if="turn.result" class="turn-result-checks">
          <span v-if="turn.result.webPassed" class="success">{{ t('网页验收通过') }} {{ turn.result.webPassed }}</span>
          <span v-if="turn.result.webFailed" class="failure">{{ t('网页断言未通过') }} {{ turn.result.webFailed }}</span>
          <span v-if="turn.result.webErrors" class="failure">{{ t('网页验收未完成') }} {{ turn.result.webErrors }}</span>
          <span v-if="turn.result.webRequestErrors">{{ t('验收请求未执行') }} {{ turn.result.webRequestErrors }} {{ t('次') }}</span>
          <span v-if="turn.result.passed" class="success">{{ t('工作区检查通过') }} {{ turn.result.passed }}</span>
          <span v-if="turn.result.failed" class="failure">{{ t('工作区检查失败') }} {{ turn.result.failed }}</span>
          <span v-if="turn.result.pending">{{ t('工作区检查待运行') }} {{ turn.result.pending }}</span>
          <span v-if="!turn.repair?.summary && !turn.verifying && !turn.result.pending && !turn.result.passed && !turn.result.failed &&
            !turn.result.webPassed && !turn.result.webFailed && !turn.result.webErrors && !turn.result.webRequestErrors">{{ t('尚无验证记录') }}</span>
          <span v-if="turn.result.skipped">{{ t('未记录') }} {{ turn.result.skipped }} {{ t('个文件') }}</span>
        </div>
        <div v-if="(turn.result?.files ?? 0) > 0 || turn.repair" class="actions">
          <button v-if="turn.result && turn.result.files > 0 && !turn.result.folder" class="action outline" type="button" :disabled="running" @click="emit('review', $event)">{{ t('查看工作区改动') }}</button>
          <button v-if="turn.result && turn.showUndo && turn.user?.turnId && !turn.user.undone" class="action outline" type="button" @click="emit('undo', turn.user.turnId)">
            {{ turn.result.folder ? t('预览与撤回') : t('撤回本轮') }}</button>
          <button v-if="turn.repair && turn.user?.turnId && (!readOnly || turn.repair.summary)" class="action outline" type="button"
            aria-haspopup="dialog" @click="emit('repair', turn.user.turnId)">
            <LoaderCircle v-if="turn.verifying" class="spinning" /><FlaskConical v-else />
            {{ turn.verifying ? t('对照运行中') : turn.repair.summary ? t('查看修复对照') : t('验证本轮修复') }}
          </button>
          <span v-if="turn.repair?.summary && !turn.verifying" class="turn-repair-status"
            :class="{ success: turn.repair.status === 'confirmed', failure: ['after_failed', 'incomplete'].includes(turn.repair.status || '') }">
            {{ t(turn.repair.summary) }}
          </span>
        </div>
      </section>
    </div>
    <div v-if="streaming" key="stream" class="agent-message live-message" :aria-label="t('BoltCode 正在回复')">
      <header class="response-heading"><img class="agent-mark" src="/icon.png" alt=""><strong>BoltCode</strong></header>
      <p class="agent-response">{{ streaming }}</p>
    </div>
  </div>
</template>
