<script setup lang="ts">
import { computed } from 'vue'
import { ChevronDown, CircleCheck, FileCode2, FileText, Files, History, Paperclip, RotateCcw } from '@lucide/vue'
import CopyButton from './CopyButton.vue'
import BrowserCheckCard from './BrowserCheckCard.vue'
import MarkdownMessage from './MarkdownMessage.vue'
import TurnActivity from './TurnActivity.vue'
import WorkspaceMemoryList from './WorkspaceMemoryList.vue'
import type { BrowserCheck, Message } from './native'

const props = defineProps<{ chatId: string; messages: Message[]; running: boolean; streaming: string; canUndo: boolean; canReplay: boolean }>()
const emit = defineEmits<{ undo: [turnId: string]; review: [event: MouseEvent]; error: [cause: unknown] }>()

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
    const showUserDetails = user && (!user.continuation || user.projectRules?.length || user.workspaceMemory || user.undone || showUndo)
    return { key, user, steps, reply: replies.join('\n\n'), errors, browserChecks, showUndo, showUserDetails, latest: index === history.length - 1 }
  }).filter(turn => !turn.user?.continuation || turn.showUserDetails || turn.steps.length || turn.reply || turn.errors.length || turn.browserChecks.length)
})

</script>

<template>
  <div class="message-stack">
    <div v-for="turn in turns" :key="turn.key" class="message transcript-turn">
      <div v-if="turn.user && turn.showUserDetails" class="user-turn">
        <div v-if="!turn.user.continuation" class="user-message">
          <p>{{ turn.user.text }}</p>
          <ul v-if="turn.user.references?.length" class="reference-chips" aria-label="引用的文件">
            <li v-for="path in turn.user.references" :key="path" :title="path"><FileCode2 /><span>{{ path }}</span></li>
          </ul>
          <ul v-if="turn.user.attachments?.length" class="reference-chips" aria-label="附件">
            <li v-for="file in turn.user.attachments" :key="file.id" :title="file.name"><Paperclip /><span>{{ file.name }}</span></li>
          </ul>
        </div>
        <span v-if="turn.user.projectRules?.length" class="turn-rules" :title="'本轮项目规则 · ' + turn.user.projectRules.join(', ')">
          <FileText /> {{ turn.user.projectRules.join(' · ') }}
        </span>
        <details v-if="turn.user.workspaceMemory" class="turn-memory">
          <summary class="turn-rules"><History /> 本轮记忆 <ChevronDown class="memory-chevron" /></summary>
          <WorkspaceMemoryList :memory="turn.user.workspaceMemory" />
        </details>
        <span v-if="turn.user.undone" class="undo-trigger muted"><CircleCheck /> 已撤回改动</span>
        <button v-else-if="turn.showUndo && turn.user.turnId && !turn.user.turnResult" class="undo-trigger" type="button" @click="emit('undo', turn.user.turnId)">
          <RotateCcw /> 撤回本轮改动
        </button>
      </div>
      <TurnActivity v-if="turn.steps.length" :steps="turn.steps" :duration-ms="turn.user?.durationMs"
        :running="running && turn.latest && turn.user?.durationMs === undefined" />
      <div v-if="turn.reply" class="agent-message">
        <header class="response-heading">
          <img class="agent-mark" src="/icon.png" alt=""><strong>BoltCode</strong>
          <div class="response-actions"><CopyButton :text="turn.reply" label="复制回复" /></div>
        </header>
        <div class="agent-response">
          <MarkdownMessage :text="turn.reply" />
        </div>
      </div>
      <p v-for="(error, errorIndex) in turn.errors" :key="errorIndex" class="failure message-error" role="status">{{ error.text }}</p>
      <BrowserCheckCard v-for="check in turn.browserChecks" :key="check.id" :check="check" :chat-id="chatId"
        :disabled="!canReplay" @error="emit('error', $event)" />
      <section v-if="turn.user?.turnResult" class="turn-result" aria-label="本轮结果">
        <div class="turn-result-heading"><Files /><strong>{{ turn.user.turnResult.status === 'done' ? '构建完成' : turn.user.turnResult.status === 'failed' ? '构建失败' : '构建已停止' }}</strong>
          <span>{{ turn.user.turnResult.folder ? '文件工具记录' : '改动' }} {{ turn.user.turnResult.files }} 个文件</span></div>
        <div class="turn-result-checks">
          <span v-if="turn.user.turnResult.passed" class="success">检查通过 {{ turn.user.turnResult.passed }}</span>
          <span v-if="turn.user.turnResult.failed" class="failure">检查失败 {{ turn.user.turnResult.failed }}</span>
          <span v-if="turn.user.turnResult.pending || (!turn.user.turnResult.passed && !turn.user.turnResult.failed)">检查未运行<span v-if="turn.user.turnResult.pending"> {{ turn.user.turnResult.pending }}</span></span>
          <span v-if="turn.user.turnResult.skipped">未记录 {{ turn.user.turnResult.skipped }} 个文件</span>
        </div>
        <div v-if="turn.user.turnResult.files > 0" class="actions">
          <button v-if="!turn.user.turnResult.folder" class="action outline" type="button" :disabled="running" @click="emit('review', $event)">查看工作区改动</button>
          <button v-if="turn.showUndo && turn.user.turnId && !turn.user.undone" class="action outline" type="button" @click="emit('undo', turn.user.turnId)">
            {{ turn.user.turnResult.folder ? '预览与撤回' : '撤回本轮' }}</button>
        </div>
      </section>
    </div>
    <div v-if="streaming" key="stream" class="agent-message live-message" aria-label="BoltCode 正在回复">
      <header class="response-heading"><img class="agent-mark" src="/icon.png" alt=""><strong>BoltCode</strong></header>
      <p class="agent-response">{{ streaming }}</p>
    </div>
  </div>
</template>
