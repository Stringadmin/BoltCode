<script setup lang="ts">
import { t, translateNotice } from './i18n'
import { computed, nextTick, onMounted, onUnmounted, ref, watch, watchEffect } from 'vue'
import {
  Archive, ArchiveRestore, ArrowDown, ArrowRight, ArrowUp, ArrowUpRight, AtSign, BrainCircuit, ChevronDown, ChevronRight, CircleAlert, CircleCheck, Columns2,
  Check, CornerUpLeft, FileCode2, Files, FolderOpen, GitBranch, Globe, History, Info, ListOrdered, Monitor, PanelLeftClose, PanelLeftOpen, Paperclip, PencilLine, Play,
  Plus, Search, Settings2, Shield, ShieldAlert, Square, Terminal, Trash2, X,
} from '@lucide/vue'
import ApprovalNotice from './ApprovalNotice.vue'
import BrowserPanel from './BrowserPanel.vue'
import ChatListItem from './ChatListItem.vue'
import ChatMessages from './ChatMessages.vue'
import ChatSearch from './ChatSearch.vue'
import DesktopToolsDialog from './DesktopToolsDialog.vue'
import FileMentions from './FileMentions.vue'
import LiveCommand from './LiveCommand.vue'
import ModelPicker from './ModelPicker.vue'
import MobileConnectionControl from './MobileConnectionControl.vue'
import PreviewControl from './PreviewControl.vue'
import PaneDivider from './PaneDivider.vue'
import RepairComparisonDialog from './RepairComparisonDialog.vue'
import ReviewPanel from './ReviewPanel.vue'
import SettingsDialog from './SettingsDialog.vue'
import UndoDialog from './UndoDialog.vue'
import WindowControls from './WindowControls.vue'
import WorkspaceMemoryList from './WorkspaceMemoryList.vue'
import WorkspaceSetup from './WorkspaceSetup.vue'
import { applyAppearance, normalizeAppearance, type Appearance } from './appearance'
import { afterDialogExit } from './motion'
import { captureReadingPosition, parseReadingPosition, restoreReadingPosition } from './readingPosition'
import { browserNative, copyText, mobileNative, native, subscribe, subscribeMobile, subscribeUpdates, updateNative, type Approval, type Attachment, type Chat, type ChatSearchHit, type Message, type MobileRequest, type Repository, type State, type TurnEvent, type UpdateState, type WorkspaceMemory } from './native'

const appState = ref<State>({
  repository: '', name: '', chats: [], running: '', checking: '', recent: [], archivedProjects: [], providers: [], models: [], modelChannels: [], fullAccess: false,
  folderWorkspace: false, backgroundChecking: false, checkRunId: '',
  projectChecks: { test: '', typecheck: '' },
  model: { id: '', label: '', provider: 'anthropic', name: '', baseURL: '', ready: false, hasKey: false },
})
const checkProgress = ref(0)
const desktopUpdate = ref<UpdateState>()
let announcedUpdate = ''
const selected = ref('')
const prompt = ref('')
const references = ref<string[]>([])
const attachments = ref<Attachment[]>([])
const picking = ref(false)
const mode = ref('build')
interface QueuedMessage {
  id: string
  text: string
  mode: string
  references: string[]
  attachments?: Attachment[]
}
type TurnRequest = QueuedMessage | { continuation: true; mode: string }
const messageQueues = ref<Record<string, QueuedMessage[]>>({})
const autoSendChat = ref('')
const dispatching = ref('')
const editingQueued = ref<{ id: string; text: string }>()
const queueEditor = ref<HTMLTextAreaElement[]>([])
const preparing = ref(false)
const initializing = ref(true)
const choosing = ref(false)
const localRun = ref('')
const phase = ref('')
const toast = ref<{ text: string; kind: 'info' | 'success' | 'error' }>()
const streaming = ref('')
const liveCommand = ref<{ chatId: string; toolId?: string; command: string; output: string; startedAt: number }>()
const approval = ref<Approval>()
const browserPanel = ref<InstanceType<typeof BrowserPanel>>()
const previewControl = ref<InstanceType<typeof PreviewControl>>()
const browserAvailable = ref(false)
const browserOpen = ref(false)
const browserView = ref<'agent' | 'manual'>('manual')
const browserRun = ref('')
const agentBrowserReady = ref(false)
const browserToggle = ref<HTMLButtonElement>()
const browserWidth = ref<number>()
const browserResizing = ref(false)
const reviewOpen = ref(false)
const reviewExpanded = ref(false)
const reviewWidth = ref<number>()
const reviewResizing = ref(false)
const followLatest = ref(true)
const stopped = ref(false)
const viewportWidth = ref(window.innerWidth)
const paneBody = ref<HTMLElement>()
const paneWidth = ref(viewportWidth.value)
const sidebarPreference = ref('')
const scroll = ref<HTMLElement>()
const conversation = ref<HTMLElement>()
const editor = ref<HTMLTextAreaElement>()
const fileMentions = ref<InstanceType<typeof FileMentions>>()
const modelPicker = ref<InstanceType<typeof ModelPicker>>()
const undoDialog = ref<InstanceType<typeof UndoDialog>>()
const repairDialog = ref<InstanceType<typeof RepairComparisonDialog>>()
const settings = ref<InstanceType<typeof SettingsDialog>>()
const chatSearch = ref<InstanceType<typeof ChatSearch>>()
const located = ref<ChatSearchHit>()
let locationRequest = 0
const desktopTools = ref<InstanceType<typeof DesktopToolsDialog>>()
const appearance = ref(loadAppearance())
applyAppearance(appearance.value)
const windowControls = ref<InstanceType<typeof WindowControls>>()
const accessDialog = ref<HTMLDialogElement>()
const updatingAccess = ref(false)
const switchingModel = ref(false)
const projects = ref<HTMLDetailsElement>()
const memoryMenu = ref<HTMLDetailsElement>()
const workspaceMemory = ref<WorkspaceMemory>()
const memoryError = ref('')
const renameDialog = ref<HTMLDialogElement>()
const renameTitle = ref('')
const renameError = ref('')
const renaming = ref(false)
const archivedOpen = ref(false)
const threadMenuElement = ref<HTMLElement>()
const threadMenu = ref<{ chat: Chat; x: number; y: number; anchor: HTMLElement }>()
const removalDialog = ref<HTMLDialogElement>()
const removalTarget = ref<
  { kind: 'chat' | 'project'; id: string; name: string } |
  { kind: 'memory'; id: string; name: string; chatID: string; projectWide: boolean }
>()
const removalAction = computed(() => removalTarget.value?.kind === 'memory' ? '删除记忆' :
  removalTarget.value?.kind === 'chat' ? '删除对话' : '移除项目')
const removalError = ref('')
const deleteProjectRecords = ref(false)
const managing = ref(false)

let stopEvents: (() => void) | undefined
let fetchVersion = 0
let incoming = ''
let frame = 0
let recordTimer: ReturnType<typeof setTimeout> | undefined
let scrollTimer: ReturnType<typeof setTimeout> | undefined
let readingTimer: ReturnType<typeof setTimeout> | undefined
let readingKey = ''
let readingRevision = 0
let scrollObserver: ResizeObserver | undefined
let lastScrollTop = 0
let lastScrollMax = 0
const pendingRecords = new Map<Chat, Message[]>()
let renameID = ''
let reviewAnchor: HTMLElement | undefined
let editorObserver: ResizeObserver | undefined
let toastTimer: ReturnType<typeof setTimeout> | undefined
let memoryRequest = 0

const chat = computed(() => appState.value.chats.find((item) => item.id === selected.value))
const reviewRevision = computed(() => `${chat.value?.messages?.length ?? 0}:${chat.value?.messages?.filter(item => item.undone).length ?? 0}`)
const folderWorkspace = computed(() => chat.value ? !!chat.value.folderWorkspace : appState.value.folderWorkspace)
const projectRules = computed(() => chat.value?.messages?.findLast(message => message.role === 'user')?.projectRules || [])
const modelGroups = computed(() => {
  const known = new Map(appState.value.modelChannels.map(channel => [channel.id, channel.label]))
  const groups = new Map<string, { id: string; label: string; models: State['models'] }>()
  for (const model of appState.value.models) {
    const id = model.channelId || 'other'
    let group = groups.get(id)
    if (!group) {
      group = { id, label: known.get(id) || t('其他模型'), models: [] }
      groups.set(id, group)
    }
    group.models.push(model)
  }
  return [...groups.values()]
})
const activeChats = computed(() => appState.value.chats.filter((item) => !item.archived))
const archivedChats = computed(() => appState.value.chats.filter((item) => item.archived))
const running = computed(() => localRun.value || appState.value.running)
const currentRunning = computed(() => running.value !== '' && running.value === selected.value)
const displayedCommand = computed(() => currentRunning.value && liveCommand.value?.chatId === selected.value ? liveCommand.value : undefined)
const actionBusy = computed(() => initializing.value || updatingAccess.value || switchingModel.value || managing.value || preparing.value)
const foregroundCheck = computed(() => !!appState.value.checking && !appState.value.backgroundChecking)
const controlsBusy = computed(() => actionBusy.value || !!appState.value.checking || !!running.value)
const composerBlocked = computed(() => actionBusy.value || foregroundCheck.value || choosing.value || (!!running.value && !currentRunning.value))
const queuedMessages = computed(() => messageQueues.value[queueKey()] || [])
const waitingMessages = computed(() => queuedMessages.value.filter(item => item.id !== dispatching.value))
const queuePaused = computed(() => autoSendChat.value !== selected.value)
const willQueue = computed(() => currentRunning.value || queuedMessages.value.length > 0)
const hasThread = computed(() => !!chat.value?.messages?.length || currentRunning.value)
const recoveryState = computed(() => {
  const entry = chat.value
  if (currentRunning.value || entry?.merged || entry?.archived) return undefined
  return entry?.runState === 'failed' || entry?.runState === 'interrupted' ? entry.runState : undefined
})
const canContinue = computed(() => !!recoveryState.value && !running.value && !composerBlocked.value)
const activeThread = computed(() => appState.value.chats.find((item) => item.id === running.value))
const sidebarCompact = computed(() => sidebarPreference.value ? sidebarPreference.value === 'compact' : viewportWidth.value < 730)
const compactPanes = computed(() => paneWidth.value < 760)
const reviewOverlay = computed(() => reviewOpen.value && !reviewExpanded.value && compactPanes.value)
const browserOverlay = computed(() => browserOpen.value && compactPanes.value)
const sessionStatus = computed(() => {
  if (chat.value && appState.value.checking === chat.value.id && !currentRunning.value) {
    return { label: appState.value.backgroundChecking ? '后台验证中' : '验证中', tone: 'running' }
  }
  if (currentRunning.value) return approval.value
    ? { label: '待确认', tone: 'attention' }
    : { label: '运行中', tone: 'running' }
  if (chat.value?.archived) return { label: '已归档', tone: 'neutral' }
  if (chat.value?.merged) return { label: '已合并', tone: 'success' }
  if (chat.value?.runState === 'interrupted') return { label: '已停止', tone: 'neutral' }
  if (chat.value?.runState === 'failed') return { label: '执行失败', tone: 'error' }
  if (chat.value?.runState === 'done') return { label: '已回复', tone: 'neutral' }
  return undefined
})

const phases: Record<string, string> = {
  Thinking: 'Agent 正在思考',
  'Writing response': '正在回复',
  'Compacting context': '正在整理上下文',
  'Retrying request': '正在重试',
  Interrupted: '已停止',
}

function report(cause: unknown) {
  showToast(cause instanceof Error ? cause.message : String(cause), 'error')
}

function showToast(text: string, kind: 'info' | 'success' | 'error' = 'info') {
  clearTimeout(toastTimer)
  toast.value = { text, kind }
  toastTimer = setTimeout(() => { toast.value = undefined }, kind === 'error' ? 4500 : 2400)
}

function readPreference(key: string): string {
  try { return localStorage.getItem('boltcode:' + key) || '' } catch { return '' }
}

function loadAppearance() {
  try { return normalizeAppearance(JSON.parse(readPreference('appearance'))) } catch { return normalizeAppearance(null) }
}

function saveAppearance(value: Appearance) {
  appearance.value = normalizeAppearance(value)
  applyAppearance(appearance.value)
  writePreference('appearance', JSON.stringify(appearance.value))
}

function writePreference(key: string, value: string) {
  try {
    if (value) localStorage.setItem('boltcode:' + key, value)
    else localStorage.removeItem('boltcode:' + key)
  } catch { /* The in-memory draft remains editable if storage is unavailable. */ }
}

function readPaneWidth(key: string) {
  const width = Number(readPreference(key))
  return Number.isFinite(width) && width > 0 ? width : undefined
}

function savePaneWidth(key: string, width: number | undefined) {
  writePreference(key, width === undefined ? '' : String(width))
}

function updateViewport() {
  viewportWidth.value = window.innerWidth
  closeThreadMenu()
}

function toggleSidebar() {
  sidebarPreference.value = sidebarCompact.value ? 'expanded' : 'compact'
  writePreference('sidebar', sidebarPreference.value)
}

function draftKey(repo = appState.value.repository, id = selected.value) {
  return 'draft:' + repo + '|' + id
}

function queueKey(repo = appState.value.repository, id = selected.value) {
  return 'queue:' + draftKey(repo, id)
}

function readingPreference(repo = appState.value.repository, id = selected.value) {
  return 'reading:' + draftKey(repo, id)
}

function saveQueue(key: string, messages: QueuedMessage[]) {
  messageQueues.value[key] = messages
  writePreference(key, messages.length ? JSON.stringify(messages) : '')
}

function loadQueue(entry: Chat) {
  const key = queueKey(appState.value.repository, entry.id)
  if (messageQueues.value[key]) return
  try {
    const value: unknown = JSON.parse(readPreference(key) || '[]')
    if (!Array.isArray(value)) return
    messageQueues.value[key] = value.filter((item): item is QueuedMessage =>
      item && typeof item.id === 'string' && typeof item.text === 'string' && !!item.text.trim() &&
      ['build', 'plan', 'ask'].includes(item.mode) && Array.isArray(item.references) &&
      item.references.every((path: unknown) => typeof path === 'string'))
    reconcileQueue(entry)
  } catch { /* Ignore malformed local storage. */ }
}

function removeQueued(key: string, id: string) {
  const items = messageQueues.value[key]
  if (items?.some(item => item.id === id)) saveQueue(key, items.filter(item => item.id !== id))
}

function reconcileQueue(entry: Chat) {
  const key = queueKey(appState.value.repository, entry.id)
  const items = messageQueues.value[key]
  if (!items?.length) return
  const accepted = new Set(entry.messages?.map(message => message.queueId).filter(Boolean))
  const remaining = items.filter(item => !accepted.has(item.id))
  if (remaining.length !== items.length) saveQueue(key, remaining)
}

function rememberDraft(event?: Event) {
  const value = event ? (event.target as HTMLTextAreaElement).value : prompt.value
  writePreference(draftKey(), value)
}

function rememberReferences(key = draftKey()) {
  writePreference('refs:' + key, references.value.length ? JSON.stringify(references.value) : '')
}

function rememberMode() {
  writePreference('mode:' + draftKey(), mode.value)
}

function readAttachments(key: string): Attachment[] {
  try {
    const value: unknown = JSON.parse(readPreference('attachments:' + key))
    return Array.isArray(value) ? value.filter(item => item && typeof item.id === 'string' && typeof item.name === 'string' &&
      typeof item.kind === 'string' && Number.isFinite(item.size)).slice(0, 4) : []
  } catch { return [] }
}

function rememberAttachments(key = draftKey()) {
  writePreference('attachments:' + key, attachments.value.length ? JSON.stringify(attachments.value) : '')
}

async function addAttachments() {
  if (picking.value || attachments.value.length >= 4) return
  const key = draftKey()
  const existing = [...attachments.value]
  picking.value = true
  try {
    const size = existing.reduce((sum, item) => sum + item.size, 0)
    const picked = await native<Attachment[]>('PickAttachments', 4 - existing.length, 20 * 1024 * 1024 - size)
    if (picked?.length) {
      const latest = key === draftKey() ? attachments.value : readAttachments(key)
      const next = [...latest, ...picked]
      writePreference('attachments:' + key, JSON.stringify(next))
      if (key === draftKey()) attachments.value = next
    }
  } catch (cause) { report(cause) }
  finally { picking.value = false }
}

async function removeAttachment(id: string) {
  const key = draftKey()
  const next = attachments.value.filter(item => item.id !== id)
  attachments.value = next
  rememberAttachments(key)
  try {
    await native('DiscardAttachment', id)
  } catch (cause) { report(cause) }
}

function restoreReferences(key: string): string[] {
  try {
    const value: unknown = JSON.parse(readPreference('refs:' + key))
    return Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string').slice(0, 6) : []
  } catch {
    return []
  }
}

function onEditorInput(event: Event) {
  rememberDraft(event)
  if (!(event as InputEvent).isComposing) fileMentions.value?.update()
}

function insertReferenceTrigger() {
  const input = editor.value
  if (!input) return
  const start = input.selectionStart
  const prefix = start > 0 && !/\s/.test(input.value[start - 1]) ? ' ' : ''
  input.setRangeText(prefix + '@', start, input.selectionEnd, 'end')
  prompt.value = input.value
  rememberDraft()
  input.focus()
  fileMentions.value?.update()
}

function addReference(path: string, start: number, end: number) {
  const input = editor.value
  if (!input || references.value.includes(path) || references.value.length >= 6) return
  input.setRangeText('', start, end, 'end')
  prompt.value = input.value
  references.value = [...references.value, path]
  rememberDraft()
  rememberReferences()
  input.focus()
}

function removeReference(path: string) {
  references.value = references.value.filter(item => item !== path)
  rememberReferences()
  editor.value?.focus()
}

function previewUndo(turn: string) {
  if (chat.value && !chat.value.merged && !chat.value.archived && !running.value && !appState.value.checking) void undoDialog.value?.show(chat.value.id, turn)
}

async function undoRestored() {
  closeReview()
  try {
    await refresh()
    showToast(chat.value?.folderWorkspace ? '已恢复所选文件' : '已撤回本轮工作区改动', 'success')
  } catch (cause) {
    report(cause)
  }
}

async function refresh() {
  flushTurnRecords()
  const version = ++fetchVersion
  const next = await native<State>('State')
  if (version !== fetchVersion) return
  const changedRepository = next.repository !== appState.value.repository
  if (changedRepository && appState.value.repository) void mobileNative('Stop').catch(report)
  if (next.agentBrowser) agentBrowserReady.value = true
  if (next.browserRun) browserRun.value = next.browserRun
  if (changedRepository) archivedOpen.value = false
  appState.value = next
  initializing.value = false
  for (const entry of next.chats) {
    loadQueue(entry)
    reconcileQueue(entry)
  }
  if (changedRepository || !next.chats.some((item) => item.id === selected.value)) {
    const remembered = readPreference('selected:' + next.repository)
    const target = next.chats.find((item) => item.id === remembered)?.id || activeChats.value[0]?.id || ''
    selectChat(target)
  }
  if (!localRun.value || next.approval) approval.value = next.approval
}

function selectChat(id: string, restoreReading = true) {
  const key = id ? readingPreference(appState.value.repository, id) : ''
  const changingView = readingKey !== key
  if (changingView) {
    saveReadingPosition()
    readingKey = ''
  }
  locationRequest++
  located.value = undefined
  closeThreadMenu()
  if (selected.value !== id) editingQueued.value = undefined
  selected.value = id
  if (chat.value?.archived) archivedOpen.value = true
  if (chat.value) loadQueue(chat.value)
  writePreference('selected:' + appState.value.repository, id)
  prompt.value = readPreference(draftKey())
  references.value = restoreReferences(draftKey())
  attachments.value = readAttachments(draftKey())
  fileMentions.value?.dismiss()
  modelPicker.value?.close()
  const savedMode = readPreference('mode:' + draftKey())
  mode.value = ['build', 'plan', 'ask'].includes(savedMode) ? savedMode : chat.value?.runMode || 'build'
  closeReview()
  if (id && browserRun.value === id) showAgentBrowser()
  if (!changingView) return
  const revision = ++readingRevision
  const previous = restoreReading && key ? parseReadingPosition(readPreference(key)) : undefined
  followLatest.value = restoreReading && !previous
  void nextTick(() => {
    if (revision !== readingRevision || selected.value !== id || !scroll.value) return
    readingKey = key
    if (previous) {
      restoreReadingPosition(scroll.value, previous)
      rememberScrollBounds()
    } else if (followLatest.value) stickToLatest()
  })
}

function openChatSearch() {
  if (!appState.value.repository || initializing.value || choosing.value || document.querySelector('dialog[open]')) return
  closeThreadMenu()
  if (projects.value) projects.value.open = false
  closeWorkspaceMemory()
  modelPicker.value?.close()
  chatSearch.value?.open()
}

function chatSearchShortcut(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing || event.altKey || event.shiftKey ||
    !(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'k') return
  if (!appState.value.repository || document.querySelector('dialog[open]')) return
  event.preventDefault()
  openChatSearch()
}

async function openSearchHit(hit: ChatSearchHit) {
  if (!appState.value.chats.some(entry => entry.id === hit.chatId)) {
    showToast('这条对话已不可用', 'info')
    return
  }
  flushTurnRecords()
  if (hit.kind === 'title' || selected.value !== hit.chatId) selectChat(hit.chatId, hit.kind === 'title')
  closeReview(false)
  closeBrowser(false)
  if (hit.kind === 'title') return
  pauseFollowing()
  const project = appState.value.repository
  const request = ++locationRequest
  const current = () => request === locationRequest && selected.value === hit.chatId && appState.value.repository === project
  const targetSelector = `[data-turn-index="${hit.turn}"] [data-search-kind="${hit.kind}"]`
  await nextTick()
  if (!current()) return
  if (!scroll.value?.querySelector(targetSelector)) {
    await refresh()
    await nextTick()
    if (!current()) return
  }
  const region = scroll.value
  const target = region?.querySelector<HTMLElement>(targetSelector)
  if (!region || !target) {
    showToast('找不到这条消息，请重新搜索', 'info')
    return
  }
  located.value = hit
  target.focus({ preventScroll: true })
  region.scrollTop += target.getBoundingClientRect().top - region.getBoundingClientRect().top - 20
  rememberScrollBounds()
  saveReadingPosition()
}

async function chooseRepository(path?: string) {
  if (choosing.value || running.value || appState.value.checking || managing.value || updatingAccess.value ||
    removalDialog.value?.open || accessDialog.value?.open) return
  if (projects.value) projects.value.open = false
  choosing.value = true
  try {
    if (path) await native('OpenRecent', path)
    else if (!await native<boolean>('ChooseRepository')) {
      showToast('已取消选择文件夹')
      return
    }
    await refresh()
  } catch (cause) {
    report(cause)
  } finally {
    choosing.value = false
  }
}

async function createChat() {
  if (!appState.value.repository) {
    await chooseRepository()
    if (!appState.value.repository) return
  }
  const latest = activeChats.value[0]
  if (latest && !latest.messages?.length && latest.id !== running.value && !messageQueues.value[queueKey(appState.value.repository, latest.id)]?.length) {
    selectChat(latest.id)
    return
  }
  const entry = await native<Chat>('NewChat')
  appState.value.chats.unshift(entry)
  selectChat(entry.id)
}

async function newChat() {
  if (preparing.value || managing.value || removalDialog.value?.open) return
  try {
    await createChat()
    await nextTick()
    editor.value?.focus()
  } catch (cause) {
    report(cause)
  }
}

function openSettings(tab?: 'models' | 'project' | 'updates', firstModel = false) {
  if (!controlsBusy.value) void settings.value?.open(tab || (desktopUpdate.value?.stage === 'ready' ? 'updates' : undefined), firstModel)
}

function applyUpdate(state: UpdateState) {
  if (state.revision < (desktopUpdate.value?.revision || 0)) return
  desktopUpdate.value = state
  if (state.stage === 'ready' && state.latest && state.latest !== announcedUpdate) {
    announcedUpdate = state.latest
    showToast('更新已下载，可在设置中重启安装', 'success')
  }
}

function openProjectSettings() {
  if (controlsBusy.value) return
  if (projects.value) projects.value.open = false
  openSettings('project')
}

async function archiveProject(path: string) {
  if (controlsBusy.value || choosing.value) return
  managing.value = true
  try {
    await native('ArchiveProject', path)
    if (projects.value) projects.value.open = false
    await refresh()
    showToast('已归档项目', 'success')
  } catch (cause) {
    report(cause)
  } finally {
    managing.value = false
  }
}

async function changeModel(id: string) {
  if (!id || id === appState.value.model.id || controlsBusy.value) return
  switchingModel.value = true
  try {
    await native('SelectModel', id)
    await refresh()
  } catch (cause) {
    report(cause)
  } finally {
    switchingModel.value = false
  }
}

function modelPickerOpened() {
  fileMentions.value?.dismiss()
  if (memoryMenu.value) memoryMenu.value.open = false
}

async function changeReasoningEffort(event: Event) {
  const select = event.target as HTMLSelectElement
  const effort = select.value
  const previous = appState.value.model.reasoningEffort || 'auto'
  select.value = previous
  const model = appState.value.model
  if (!model.ready || controlsBusy.value || effort === previous) return
  switchingModel.value = true
  try {
    await native('SetModelReasoningEffort', model.id, effort)
    await refresh()
  } catch (cause) {
    report(cause)
  } finally {
    switchingModel.value = false
  }
}

async function modelSaved(focusComposer = false) {
  try {
    await refresh()
    if (focusComposer && appState.value.repository) {
      await nextTick()
      editor.value?.focus()
    }
  } catch (cause) {
    report(cause)
  }
}

function toggleAccess() {
  if (controlsBusy.value || choosing.value || !appState.value.repository) return
  if (appState.value.fullAccess) void setAccess(false)
  else if (!accessDialog.value?.open) accessDialog.value?.showModal()
}

async function setAccess(enabled: boolean) {
  const repository = appState.value.repository
  if (!repository || controlsBusy.value || choosing.value || (enabled && !accessDialog.value?.open)) return
  updatingAccess.value = true
  try {
    await native('SetFullAccess', repository, enabled)
    if (appState.value.repository === repository) appState.value.fullAccess = enabled
    accessDialog.value?.close()
  } catch (cause) {
    accessDialog.value?.close()
    report(cause)
  } finally {
    updatingAccess.value = false
  }
}

function clearMessageDraft(key: string) {
  writePreference(key, '')
  writePreference('refs:' + key, '')
  writePreference('attachments:' + key, '')
  if (key !== draftKey()) return
  prompt.value = ''
  references.value = []
  attachments.value = []
  fileMentions.value?.dismiss()
}

function enqueue(entry: Chat, item: QueuedMessage, oldDraft: string) {
  const key = queueKey(appState.value.repository, entry.id)
  const existing = messageQueues.value[key] || []
  saveQueue(key, [...existing, item])
  clearMessageDraft(oldDraft)
  // A paused queue needs an explicit resume, including when a prior run failed.
  if (!existing.some(message => message.id !== dispatching.value) && !(currentRunning.value && stopped.value)) autoSendChat.value = entry.id
}

async function onMobileRequest(request: MobileRequest) {
  if (!await mobileNative<boolean>('Claim', request.id)) return
  let message = ''
  try {
    const entry = appState.value.chats.find(item => item.id === request.chatId && !item.archived && !item.merged)
    if (!entry) throw new Error('对话已不可用')
    if (request.op === 'stop') {
      if (running.value !== entry.id) throw new Error('任务已结束')
      void stop()
    } else {
      if (actionBusy.value || foregroundCheck.value || choosing.value) throw new Error('桌面正在处理请求，请稍后重试')
      if (!appState.value.model.ready) throw new Error('请先在桌面配置模型')
      if (request.op === 'resume') {
        if (running.value || (entry.runState !== 'failed' && entry.runState !== 'interrupted')) throw new Error('当前没有可继续的任务')
        void sendTurn(entry, { continuation: true, mode: entry.runMode || 'build' })
      } else {
        if ((running.value && running.value !== entry.id) || (autoSendChat.value && autoSendChat.value !== entry.id)) {
          throw new Error('另一条对话正在运行')
        }
        loadQueue(entry)
        const key = queueKey(appState.value.repository, entry.id)
        const items = messageQueues.value[key] || []
        if (!items.some(item => item.id === request.id) && !entry.messages?.some(item => item.queueId === request.id)) {
          if (items.length >= 30) throw new Error('待发送消息已满')
          saveQueue(key, [...items, { id: request.id, text: request.text, mode: entry.runMode || 'build', references: [] }])
          if (!items.some(item => item.id !== dispatching.value) && (!running.value || !stopped.value)) autoSendChat.value = entry.id
        }
      }
    }
  } catch (cause) {
    message = cause instanceof Error ? cause.message : String(cause)
  }
  await mobileNative('Complete', request.id, message)
}

function editQueued(item: QueuedMessage) {
  if (item.id === dispatching.value) return
  editingQueued.value = { id: item.id, text: item.text }
  void nextTick(() => queueEditor.value[0]?.focus())
}

function saveQueuedEdit() {
  const edit = editingQueued.value
  if (!edit?.text.trim()) return
  saveQueue(queueKey(), queuedMessages.value.map(item => item.id === edit.id ? { ...item, text: edit.text.trim() } : item))
  editingQueued.value = undefined
}

function retractQueued(item: QueuedMessage) {
  if (picking.value || item.id === dispatching.value) return
  if (prompt.value.trim() || references.value.length || attachments.value.length) {
    showToast('输入框已有草稿。可先处理草稿，或直接编辑排队消息。')
    return
  }
  if (editingQueued.value?.id === item.id) editingQueued.value = undefined
  fillComposer(item)
  removeQueued(queueKey(), item.id)
  void nextTick(() => editor.value?.focus())
}

function fillComposer(item: QueuedMessage) {
  prompt.value = item.text
  references.value = [...item.references]
  attachments.value = [...(item.attachments || [])]
  mode.value = item.mode
  rememberDraft()
  rememberReferences()
  rememberAttachments()
  rememberMode()
}

function resumeQueue() {
  if (!chat.value || running.value || composerBlocked.value) return
  if (!appState.value.model.ready) {
    openSettings('models')
    return
  }
  autoSendChat.value = chat.value.id
}

function prioritizeQueued(item: QueuedMessage) {
  if (!chat.value || composerBlocked.value || editingQueued.value || item.id === dispatching.value) return
  const items = queuedMessages.value
  const sending = items.filter(entry => entry.id === dispatching.value)
  saveQueue(queueKey(), [...sending, item, ...items.filter(entry => entry.id !== item.id && entry.id !== dispatching.value)])
  if (!appState.value.model.ready) {
    openSettings('models')
    return
  }
  autoSendChat.value = chat.value.id
}

function settleQueue(id: string, runState?: Chat['runState'], failed = false) {
  if (failed || (runState !== 'done' && !(stopped.value && runState === 'interrupted'))) {
    if (autoSendChat.value === id) autoSendChat.value = ''
    return
  }
  if (stopped.value && messageQueues.value[queueKey(appState.value.repository, id)]?.length) autoSendChat.value = id
}

async function submit() {
  if ((!prompt.value.trim() && !attachments.value.length) || composerBlocked.value || picking.value || chat.value?.merged || chat.value?.archived) return
  const text = prompt.value.trim() || t('请查看这些附件。')
  const oldDraft = draftKey()
  const item = {
    id: crypto.randomUUID(), text, mode: mode.value,
    references: [...references.value],
    attachments: [...attachments.value],
  }
  if (chat.value && currentRunning.value) {
    enqueue(chat.value, item, oldDraft)
    return
  }
  preparing.value = true
  try {
    if (!appState.value.repository) await chooseRepository()
    if (!appState.value.repository) return
    if (!appState.value.model.ready) {
      if (!prompt.value.trim() && !references.value.length && !attachments.value.length) {
        fillComposer(item)
        if (oldDraft !== draftKey()) clearMessageDraft(oldDraft)
      }
      preparing.value = false
      openSettings('models', !hasThread.value)
      return
    }
    if (!chat.value) {
      await createChat()
      if (chat.value && !prompt.value.trim() && !references.value.length && !attachments.value.length) {
        mode.value = item.mode
        rememberMode()
      }
    }
    const entry = chat.value
    if (!entry || entry.merged || entry.archived) return
    if (queuedMessages.value.length) {
      enqueue(entry, item, oldDraft)
      return
    }
    // Keep the first send recoverable until the native transcript commits it.
    // dispatching hides this entry from the visible queue during a direct send.
    saveQueue(queueKey(appState.value.repository, entry.id), [item])
    clearMessageDraft(oldDraft)
    void sendTurn(entry, item, true)
  } catch (cause) {
    report(cause)
  } finally {
    preparing.value = false
  }
}

async function sendTurn(entry: Chat, request: TurnRequest, restoreDraftOnRejection = false) {
  const item = 'id' in request ? request : undefined
  const repository = appState.value.repository
  const key = queueKey(repository, entry.id)
  localRun.value = entry.id
  dispatching.value = item?.id || ''
  stopped.value = false
  if (selected.value === entry.id) {
    closeReview()
    fileMentions.value?.dismiss()
    // Automatic queue dispatch should not pull the reader out of older messages.
    if (restoreDraftOnRejection || !item) jumpLatest()
  }
  if (item && !entry.messages?.length && entry.title === '新对话') entry.title = [...item.text.split(/\s+/).join(' ')].slice(0, 30).join('')
  ;(entry.messages ??= []).push(item
    ? { role: 'user', text: item.text, references: item.references, attachments: item.attachments, queueId: item.id }
    : { role: 'user', text: '', continuation: true })
  phase.value = !item || entry.folderWorkspace || entry.branch ? phases.Thinking : '正在初始化工作区'
  let failure: unknown
  try {
    if (item) {
      await native('SendQueuedAttachments', entry.id, item.text, item.mode, item.references, item.id,
        (item.attachments || []).map(attachment => attachment.id))
      removeQueued(key, item.id)
    } else await native('ResumeTask', entry.id, request.mode)
  } catch (cause) {
    failure = cause
  }
  try {
    await refresh()
    const updated = appState.value.chats.find(chat => chat.id === entry.id)
    settleQueue(entry.id, updated?.runState, !!failure)
    if (failure && updated?.messages?.at(-1)?.role !== 'error') report(failure)
    if (failure && item && restoreDraftOnRejection && messageQueues.value[key]?.some(message => message.id === item.id)) {
      if (appState.value.repository === repository && selected.value === entry.id && !prompt.value.trim() && !references.value.length && !attachments.value.length) {
        fillComposer(item)
        removeQueued(key, item.id)
      }
    }
  } catch (cause) {
    autoSendChat.value = ''
    // If both the send and the state read failed, keep the persisted queue as
    // the retry source. The native queue ID still deduplicates a committed turn.
    if (failure && item && messageQueues.value[key]?.some(message => message.id === item.id)) {
      const optimisticIndex = entry.messages?.findIndex(message => message.queueId === item.id) ?? -1
      if (optimisticIndex >= 0) entry.messages?.splice(optimisticIndex, 1)
    }
    report(failure || cause)
  } finally {
    dispatching.value = ''
    localRun.value = ''
    phase.value = ''
    resetStream()
    if (liveCommand.value?.chatId === entry.id) liveCommand.value = undefined
    approval.value = undefined
  }
}

watchEffect(() => {
  const id = autoSendChat.value
  if (!id || running.value || actionBusy.value || foregroundCheck.value || choosing.value || !appState.value.model.ready) return
  const entry = appState.value.chats.find(chat => chat.id === id)
  const next = messageQueues.value[queueKey(appState.value.repository, id)]?.[0]
  if (!entry || entry.archived || entry.merged || !next) {
    autoSendChat.value = ''
    return
  }
  if (selected.value === id && editingQueued.value) return
  void sendTurn(entry, next)
}, { flush: 'post' })

async function stop() {
  if (!running.value || stopped.value) return
  stopped.value = true
  phase.value = '正在停止'
  try {
    await native('Stop', running.value)
  } catch (cause) {
    stopped.value = false
    report(cause)
  }
}

function queueDelta(text: string) {
  incoming += text
  if (!frame) frame = requestAnimationFrame(() => {
    streaming.value += incoming
    incoming = ''
    frame = 0
  })
}

function resetStream() {
  if (frame) cancelAnimationFrame(frame)
  frame = 0
  incoming = ''
  streaming.value = ''
}

function queueTurnRecord(entry: Chat, record: Message) {
  let records = pendingRecords.get(entry)
  if (!records) {
    records = []
    pendingRecords.set(entry, records)
  }
  records.push(record)
  if (!recordTimer) recordTimer = setTimeout(flushTurnRecords, 24)
}

function flushTurnRecords() {
  clearTimeout(recordTimer)
  recordTimer = undefined
  for (const [entry, records] of pendingRecords) {
    // A refresh installs the native transcript. Events queued for the previous
    // object must never append a second copy to the refreshed conversation.
    if (appState.value.chats.includes(entry)) (entry.messages ??= []).push(...records)
  }
  pendingRecords.clear()
}

function onTurn(event: TurnEvent) {
  const entry = appState.value.chats.find((item) => item.id === event.chatId)
  if (!entry) return
  switch (event.kind) {
    case 'checks_started':
      appState.value.checking = event.chatId
      appState.value.backgroundChecking = !!event.background
      appState.value.checkRunId = event.checkRunId || ''
      appState.value.repairTurn = event.repairTurn
      break
    case 'checks_progress':
      if (event.chatId === selected.value && event.checkRunId === appState.value.checkRunId) checkProgress.value++
      break
    case 'checks_finished':
      if (appState.value.checking === event.chatId && appState.value.checkRunId === (event.checkRunId || '')) {
        appState.value.checking = ''
        appState.value.backgroundChecking = false
        appState.value.checkRunId = ''
        appState.value.repairTurn = undefined
      }
      if (event.background && event.text) showToast(event.text, event.failed ? 'error' : 'info')
      if (!running.value) void refresh().catch(report)
      break
    case 'started':
      appState.value.running = event.chatId
      if (event.queueId) removeQueued(queueKey(appState.value.repository, event.chatId), event.queueId)
      const message = entry.messages?.findLast(item => item.role === 'user')
      if (message) {
        message.projectRules = event.projectRules
        message.workspaceMemory = event.workspaceMemory
      }
      break
    case 'finished':
      if (browserRun.value === event.chatId) browserRun.value = ''
      if (liveCommand.value?.chatId === event.chatId) liveCommand.value = undefined
      flushTurnRecords()
      if (localRun.value) appState.value.running = ''
      phase.value = ''
      const completed = entry.messages?.findLast(item => item.role === 'user')
      if (completed) {
        completed.durationMs = event.durationMs
        completed.timing = event.timing
      }
      resetStream()
      approval.value = undefined
      if (!localRun.value) void settleReconnectedTurn(event.chatId)
      break
    case 'preview_changed':
      if (event.chatId === selected.value) void previewControl.value?.refresh()
      break
    case 'browser_started':
      browserRun.value = event.chatId
      agentBrowserReady.value = true
      if (event.chatId === selected.value) showAgentBrowser()
      break
    case 'browser_check': {
      const check = event.browserCheck
      if (!check) break
      flushTurnRecords()
      const messages = entry.messages ??= []
      const index = messages.findIndex(message => message.browserCheck?.id === check.id)
      if (index >= 0) messages[index]!.browserCheck = check
      else messages.push({ role: 'browser_check', text: '', browserCheck: check })
      break
    }
    case 'plan_updated': {
      const message = entry.messages?.findLast(item => item.role === 'user')
      if (message) message.plan = event.plan || []
      break
    }
    case 'phase':
      phase.value = phases[event.text || ''] || 'Agent 执行中'
      break
    case 'text_delta':
      queueDelta(event.text || '')
      break
    case 'text_reset':
      resetStream()
      break
    case 'text':
      resetStream()
      queueTurnRecord(entry, { role: 'assistant', text: event.text || '', progress: event.progress })
      break
    case 'tool_started':
      phase.value = event.detail || 'Agent 执行中'
      break
    case 'command_output': {
      const active = liveCommand.value
      const startedAt = active?.chatId === event.chatId && active.toolId === event.toolId
        ? active.startedAt : performance.now() - (event.durationMs ?? 0)
      liveCommand.value = { chatId: event.chatId, toolId: event.toolId, command: event.detail || '', output: event.output || '', startedAt }
      break
    }
    case 'tool_finished':
      if (liveCommand.value?.chatId === event.chatId && liveCommand.value.toolId === event.toolId) {
        liveCommand.value = undefined
        phase.value = phases.Thinking
      }
      queueTurnRecord(entry, { role: 'tool', text: event.text || '', detail: event.detail, failed: event.failed,
        output: event.output, recovery: event.recovery, durationMs: event.durationMs })
      break
    case 'confirm':
      approval.value = event.prompt
      break
    case 'confirmed':
      if (approval.value?.id === event.prompt?.id) approval.value = undefined
      break
  }
}

async function settleReconnectedTurn(id: string) {
  localRun.value = id
  try {
    await refresh()
    settleQueue(id, appState.value.chats.find(entry => entry.id === id)?.runState)
  } catch (cause) {
    autoSendChat.value = ''
    appState.value.running = ''
    report(cause)
  } finally {
    localRun.value = ''
  }
}

async function answerApproval(allowed: boolean) {
  const id = approval.value?.id
  if (!id) return
  try {
    await native('AnswerApproval', id, allowed)
    if (approval.value?.id === id) approval.value = undefined
  } catch (cause) {
    report(cause)
  }
}

async function openDesktopTools() {
  if (controlsBusy.value) return
  try {
    if (!chat.value && appState.value.repository) await createChat()
    await desktopTools.value?.show(chat.value?.id || '')
  } catch (cause) { report(cause) }
}

function closeReview(restoreFocus = false) {
  const focusedBeforeReview = reviewAnchor
  reviewOpen.value = false
  reviewExpanded.value = false
  reviewAnchor = undefined
  if (restoreFocus && focusedBeforeReview) {
    void nextTick(() => {
      if (!reviewOpen.value && focusedBeforeReview.isConnected) focusedBeforeReview.focus({ preventScroll: true })
    })
  }
}

async function loadWorkspaceMemory(keepCurrent = false) {
  const menu = memoryMenu.value
  const id = selected.value
  const request = ++memoryRequest
  if (!menu?.open || !id) return
  if (!keepCurrent) workspaceMemory.value = undefined
  memoryError.value = ''
  fileMentions.value?.dismiss()
  try {
    const data = await native<WorkspaceMemory>('ReadWorkspaceMemory', id)
    if (memoryMenu.value === menu && menu.open && selected.value === id && request === memoryRequest) workspaceMemory.value = data
  } catch {
    if (memoryMenu.value === menu && menu.open && selected.value === id && request === memoryRequest) memoryError.value = '无法读取工作区记忆'
  }
}

function closeWorkspaceMemory(restoreFocus = false) {
  const menu = memoryMenu.value
  if (!menu?.open) return
  menu.open = false
  if (restoreFocus) menu.querySelector('summary')?.focus({ preventScroll: true })
}

async function openThreadMenu(event: MouseEvent | KeyboardEvent, item: Chat) {
  if (controlsBusy.value || choosing.value) return
  const anchor = event.currentTarget
  if (!(anchor instanceof HTMLElement)) return
  const rect = anchor.getBoundingClientRect()
  const pointer = event instanceof MouseEvent && (event.clientX !== 0 || event.clientY !== 0)
  const x = pointer ? event.clientX : rect.left + 10
  const y = pointer ? event.clientY : rect.bottom + 3
  threadMenu.value = { chat: item, x, y, anchor }
  await nextTick()
  const menu = threadMenuElement.value
  const current = threadMenu.value
  if (!menu || !current || current.anchor !== anchor) return
  current.x = Math.max(6, Math.min(x, window.innerWidth - menu.offsetWidth - 6))
  current.y = Math.max(6, Math.min(y, window.innerHeight - menu.offsetHeight - 6))
  menu.querySelector<HTMLElement>('button')?.focus()
}

function closeThreadMenu(restoreFocus = false) {
  const anchor = threadMenu.value?.anchor
  threadMenu.value = undefined
  if (restoreFocus) anchor?.focus()
}

function threadMenuKey(event: KeyboardEvent) {
  const items = Array.from(threadMenuElement.value?.querySelectorAll('button:not(:disabled)') || [])
  const current = items.indexOf(document.activeElement as HTMLButtonElement)
  switch (event.key) {
    case 'ArrowDown':
    case 'ArrowUp':
      event.preventDefault()
      items.at((current + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length)?.focus()
      break
    case 'Tab':
      closeThreadMenu(true)
      break
  }
}

async function setArchived(item: Chat, archived: boolean) {
  if (controlsBusy.value || choosing.value) return
  closeThreadMenu()
  managing.value = true
  try {
    await native('SetChatArchived', item.id, archived)
    await refresh()
    if (archived && selected.value === item.id) selectChat(activeChats.value[0]?.id || '')
    showToast(archived ? '已归档对话' : '已移出归档', 'success')
  } catch (cause) {
    report(cause)
  } finally {
    managing.value = false
  }
}

function confirmChatRemoval(item: Chat) {
  closeThreadMenu(true)
  void showRemovalDialog({ kind: 'chat', id: item.id, name: item.title })
}

function confirmProjectRemoval(item: Repository) {
  void showRemovalDialog({ kind: 'project', id: item.path, name: item.name })
}

function confirmMemoryRemoval(id: string, name: string, projectWide: boolean) {
  if (selected.value && !controlsBusy.value) void showRemovalDialog({ kind: 'memory', id, name, chatID: selected.value, projectWide })
}

async function showRemovalDialog(target: NonNullable<typeof removalTarget.value>) {
  removalError.value = ''
  deleteProjectRecords.value = false
  removalTarget.value = target
  await nextTick()
  removalDialog.value?.showModal()
}

function clearProjectDrafts(repository: string) {
  const queuePrefix = queueKey(repository, '')
  const readingPrefix = readingPreference(repository, '')
  if (readingKey.startsWith(readingPrefix)) readingKey = ''
  for (const key of Object.keys(messageQueues.value)) {
    if (key.startsWith(queuePrefix)) delete messageQueues.value[key]
  }
  try {
    const key = draftKey(repository, '')
    const prefixes = ['boltcode:' + key, 'boltcode:refs:' + key, 'boltcode:attachments:' + key, 'boltcode:mode:' + key, 'boltcode:' + queuePrefix, 'boltcode:' + readingPrefix]
    for (const key of Object.keys(localStorage)) {
      if (prefixes.some((prefix) => key.startsWith(prefix))) localStorage.removeItem(key)
    }
    writePreference('selected:' + repository, '')
  } catch { /* The native records are already removed. */ }
}

async function removeRecords() {
  const target = removalTarget.value
  if (!target || controlsBusy.value || choosing.value) return
  removalError.value = ''
  managing.value = true
  try {
    if (target.kind === 'memory') {
      await native('DeleteWorkspaceMemory', target.chatID, target.id)
      await loadWorkspaceMemory(true)
      removalDialog.value?.close()
      showToast('已删除记忆', 'success')
      return
    }
    if (target.kind === 'chat') {
      const key = draftKey(appState.value.repository, target.id)
      await native('DeleteChat', target.id)
      const reading = readingPreference(appState.value.repository, target.id)
      if (readingKey === reading) readingKey = ''
      writePreference(reading, '')
      writePreference(key, '')
      writePreference('refs:' + key, '')
      writePreference('attachments:' + key, '')
      writePreference('mode:' + key, '')
      saveQueue(queueKey(appState.value.repository, target.id), [])
    } else {
      const deleteRecords = deleteProjectRecords.value
      await native('RemoveProject', target.id, deleteRecords)
      if (deleteRecords) clearProjectDrafts(target.id)
      if (projects.value) projects.value.open = false
    }
    removalDialog.value?.close()
    await refresh()
    showToast(target.kind === 'chat' ? '已删除对话' : '已移除项目', 'success')
  } catch (cause) {
    if (removalDialog.value?.open) removalError.value = cause instanceof Error ? cause.message : String(cause)
    else report(cause)
  } finally {
    managing.value = false
    if (target.kind === 'memory' && !removalDialog.value?.open) {
      void nextTick(() => memoryMenu.value?.querySelector<HTMLButtonElement>('.workspace-memory-header button')?.focus({ preventScroll: true }))
    }
  }
}

function dismissMenus(event: PointerEvent) {
  if (threadMenu.value && !threadMenuElement.value?.contains(event.target as Node)) closeThreadMenu()
  if (projects.value?.open && !projects.value.contains(event.target as Node)) projects.value.open = false
  const confirmingMemory = removalTarget.value?.kind === 'memory' && removalDialog.value?.open
  if (memoryMenu.value?.open && !confirmingMemory && !memoryMenu.value.contains(event.target as Node)) memoryMenu.value.open = false
}

function closeOverlay(event: KeyboardEvent) {
  if (event.defaultPrevented || document.querySelector('dialog[open]')) return
  if (CSS.supports('selector(select:open)') && document.querySelector('.menu-select:open')) return
  if (threadMenu.value) closeThreadMenu(true)
  else if (memoryMenu.value?.open) closeWorkspaceMemory(true)
  else if (projects.value?.open) projects.value.open = false
  else if (reviewExpanded.value) reviewExpanded.value = false
  else if (browserOpen.value) closeBrowser()
  else closeReview(true)
}

function toggleBrowser() {
  if (browserOpen.value) closeBrowser()
  else {
    closeReview()
    browserOpen.value = true
  }
}

async function openProjectPreview(url: string) {
  closeReview()
  browserView.value = 'manual'
  browserOpen.value = true
  await nextTick()
  browserPanel.value?.openPreview(url)
}

function showAgentBrowser() {
  closeReview()
  browserView.value = 'agent'
  browserOpen.value = true
}

function closeBrowser(restoreFocus = true) {
  browserOpen.value = false
  if (restoreFocus) browserToggle.value?.focus({ preventScroll: true })
}

function openReview(event?: MouseEvent) {
  if (!chat.value?.branch || running.value) return
  closeBrowser(false)
  const trigger = event?.currentTarget
  reviewAnchor = trigger instanceof HTMLElement ? trigger : undefined
  reviewOpen.value = true
}

async function copyWorkspace() {
  try {
    const path = chat.value ? await native<string>('WorktreePath', chat.value.id) : appState.value.repository
    if (!path) return
    await copyText(path)
    showToast('已复制工作区路径', 'success')
  } catch (cause) {
    report(cause)
  }
}

function openRename() {
  if (!chat.value) return
  renameID = chat.value.id
  renameTitle.value = chat.value.title
  renameError.value = ''
  renameDialog.value?.showModal()
}

async function saveRename() {
  renaming.value = true
  renameError.value = ''
  try {
    await native('RenameChat', renameID, renameTitle.value)
    renameDialog.value?.close()
    await refresh()
  } catch (cause) {
    renameError.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    renaming.value = false
  }
}

function markScroll() {
  const region = scroll.value
  if (!region || !readingKey) return
  const top = region.scrollTop
  const max = region.scrollHeight - region.clientHeight
  // Expanding output or measuring offscreen rows can move the scroll anchor.
  if (max === lastScrollMax) {
    const atEnd = max - top <= 2
    if (top < lastScrollTop - 1 && !atEnd) pauseFollowing()
    if (top > lastScrollTop + 1 && atEnd) followLatest.value = true
  }
  lastScrollTop = top
  lastScrollMax = max
  scheduleReadingSave()
}

function pauseFollowing() {
  followLatest.value = false
  clearTimeout(scrollTimer)
  scrollTimer = undefined
  scheduleReadingSave()
}

function scrollWheel(event: WheelEvent) {
  if (event.ctrlKey || event.target instanceof Element && event.target.closest('.tool-output pre, .code-block pre')) return
  if (event.deltaY < 0) pauseFollowing()
  else if (event.deltaY > 0 && scroll.value) {
    const region = scroll.value
    if (region.scrollHeight - region.scrollTop - region.clientHeight <= 2) {
      followLatest.value = true
      scheduleReadingSave()
    }
  }
}

function scrollKey(event: KeyboardEvent) {
  if (event.key === 'PageUp' || event.key === 'Home' || event.key === 'ArrowUp') pauseFollowing()
}

function stickToLatest() {
  if (!scroll.value) return
  scroll.value.scrollTop = scroll.value.scrollHeight
  rememberScrollBounds()
}

function rememberScrollBounds() {
  const region = scroll.value
  if (!region) return
  lastScrollTop = region.scrollTop
  lastScrollMax = region.scrollHeight - region.clientHeight
}

function saveReadingPosition() {
  clearTimeout(readingTimer)
  readingTimer = undefined
  const region = scroll.value
  if (!readingKey || !region?.clientHeight) return
  const atEnd = region.scrollHeight - region.clientHeight - region.scrollTop <= 2
  const saved = followLatest.value || atEnd ? '' : JSON.stringify(captureReadingPosition(region))
  if (saved !== readPreference(readingKey)) writePreference(readingKey, saved)
}

function scheduleReadingSave() {
  if (!readingKey) return
  clearTimeout(readingTimer)
  readingTimer = setTimeout(saveReadingPosition, 120)
}

function scheduleLatestScroll() {
  if (!followLatest.value || scrollTimer) return
  scrollTimer = setTimeout(() => {
    scrollTimer = undefined
    if (followLatest.value) stickToLatest()
  }, 16)
}

function jumpLatest() {
  located.value = undefined
  followLatest.value = true
  stickToLatest()
  saveReadingPosition()
}

function resume(sendQueue: boolean) {
  if (!chat.value || !canContinue.value) return
  if (sendQueue && (!waitingMessages.value.length || editingQueued.value)) return
  if (!appState.value.model.ready) {
    openSettings('models')
    return
  }
  if (sendQueue) autoSendChat.value = chat.value.id
  void sendTurn(chat.value, { continuation: true, mode: chat.value.runMode || mode.value })
}

function editorKey(event: KeyboardEvent) {
  if (fileMentions.value?.handleKey(event)) return
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing && event.keyCode !== 229) {
    event.preventDefault()
    void submit()
  }
}

function resizeEditor() {
  const element = editor.value
  if (!element) return
  element.style.height = '0px'
  element.style.height = Math.min(176, Math.max(48, element.scrollHeight)) + 'px'
}

watch(prompt, resizeEditor, { flush: 'post' })
watch(selected, () => {
  if (memoryMenu.value) memoryMenu.value.open = false
})
watch(editor, (element) => {
  editorObserver?.disconnect()
  if (!element) return
  let previousWidth = element.clientWidth
  editorObserver = new ResizeObserver(() => {
    if (element.clientWidth === previousWidth) return
    previousWidth = element.clientWidth
    resizeEditor()
  })
  editorObserver.observe(element)
  resizeEditor()
}, { flush: 'post' })

watch([() => chat.value?.messages?.length, () => waitingMessages.value.length, currentRunning, phase, streaming, approval], scheduleLatestScroll, { flush: 'post' })

watchEffect(() => {
  const project = appState.value.repository
  if (!project) return
  const queues: Record<string, string[]> = {}
  for (const entry of appState.value.chats) {
    const messages = messageQueues.value[queueKey(project, entry.id)]?.filter(item => item.id !== dispatching.value)
    if (messages?.length) queues[entry.id] = messages.map(item => item.text)
  }
  void mobileNative('UpdateQueues', project, queues).catch(() => {})
}, { flush: 'post' })

let stopMobileEvents: (() => void) | undefined
let stopUpdateEvents: (() => void) | undefined
let paneObserver: ResizeObserver | undefined
onMounted(async () => {
  scrollObserver = new ResizeObserver(scheduleLatestScroll)
  if (scroll.value) scrollObserver.observe(scroll.value)
  if (conversation.value) scrollObserver.observe(conversation.value)
  if (paneBody.value) {
    paneWidth.value = paneBody.value.clientWidth
    paneObserver = new ResizeObserver(([entry]) => { paneWidth.value = entry.contentRect.width })
    paneObserver.observe(paneBody.value)
  }
  sidebarPreference.value = readPreference('sidebar')
  reviewWidth.value = readPaneWidth('review-width')
  browserWidth.value = readPaneWidth('browser-width')
  window.addEventListener('resize', updateViewport)
  window.addEventListener('keydown', chatSearchShortcut)
  window.addEventListener('pagehide', saveReadingPosition)
  void browserNative<boolean>('Available').then((available) => { browserAvailable.value = available }).catch(report)
  void subscribeUpdates(applyUpdate).then(async unsubscribe => {
    stopUpdateEvents = unsubscribe
    applyUpdate(await updateNative<UpdateState>('State'))
  }).catch(report)
  try {
    stopEvents = await subscribe(onTurn)
    stopMobileEvents = await subscribeMobile(request => { void onMobileRequest(request).catch(report) })
    await refresh()
  } catch (cause) {
    report(cause)
  } finally {
    initializing.value = false
  }
})
onUnmounted(() => {
  stopEvents?.()
  stopMobileEvents?.()
  stopUpdateEvents?.()
  clearTimeout(recordTimer)
  clearTimeout(scrollTimer)
  clearTimeout(readingTimer)
  clearTimeout(toastTimer)
  pendingRecords.clear()
  scrollObserver?.disconnect()
  paneObserver?.disconnect()
  resetStream()
  editorObserver?.disconnect()
  window.removeEventListener('resize', updateViewport)
  window.removeEventListener('keydown', chatSearchShortcut)
  window.removeEventListener('pagehide', saveReadingPosition)
})
</script>

<template>
  <div class="window" :class="{ 'compact-sidebar': sidebarCompact }" @pointerdown.capture="dismissMenus"
    @keydown.esc="closeOverlay" @keydown.ctrl.n.prevent="newChat" @keydown.ctrl.o.prevent="chooseRepository()">
    <aside class="sidebar" :aria-label="t('对话导航')">
      <div class="sidebar-header">
        <div class="brand window-drag" @dblclick="windowControls?.toggleMaximise()"><img src="/icon.png" alt="" draggable="false"><strong :aria-hidden="sidebarCompact">BoltCode</strong></div>
        <button class="quiet-icon sidebar-toggle" type="button" :aria-expanded="!sidebarCompact"
          :aria-label="sidebarCompact ? t('展开侧栏') : t('收起侧栏')"
          :title="sidebarCompact ? t('展开侧栏') : t('收起侧栏')" @click="toggleSidebar">
          <PanelLeftOpen v-if="sidebarCompact" /><PanelLeftClose v-else />
        </button>
      </div>
      <details ref="projects" class="project-switcher">
        <summary class="repository" :title="appState.repository || t('打开项目 · Ctrl+O')" :aria-label="t('切换项目')">
          <span class="repository-icon"><FolderOpen /></span>
          <span class="repository-label"><small>{{ t('工作区') }}</small><strong>{{ appState.name || t('选择项目') }}</strong></span>
          <ChevronDown />
        </summary>
        <div class="project-menu">
          <button type="button" :disabled="controlsBusy || choosing" @click="chooseRepository()"><FolderOpen /> {{ t('打开文件夹…') }}</button>
          <button type="button" :disabled="controlsBusy" @click="openProjectSettings"><Settings2 /> {{ t('项目设置') }}</button>
          <div v-if="appState.recent.length" class="project-history">
            <span>{{ t('最近打开') }}</span>
            <div v-for="item in appState.recent" :key="item.path" class="project-row">
              <button type="button" :title="item.path" :aria-pressed="item.path === appState.repository"
                :disabled="controlsBusy || choosing" @click="chooseRepository(item.path)">
                <FolderOpen /><span><strong>{{ item.name }}</strong><small>{{ item.path }}</small></span>
                <CircleCheck v-if="item.path === appState.repository" />
              </button>
              <button class="project-archive" type="button" :aria-label="t('归档项目 ') + item.name" :title="t('归档项目')"
                :disabled="controlsBusy || choosing" @click="archiveProject(item.path)"><Archive /></button>
              <button class="project-remove" type="button" :aria-label="t('移除项目 ') + item.name" :title="t('移除项目')"
                :disabled="controlsBusy || choosing" @click="confirmProjectRemoval(item)"><Trash2 /></button>
            </div>
          </div>
        </div>
      </details>
      <button class="action new-thread" :aria-label="t('新对话')" :title="t('新对话 · Ctrl+N')" :disabled="initializing || choosing" @click="newChat">
        <Plus /><span>{{ t('新对话') }}</span>
      </button>
      <nav class="threads" :aria-label="t('最近对话')">
        <div v-if="activeChats.length || archivedChats.length" class="thread-heading">
          <p class="section-caption">{{ t('对话') }}</p>
          <button class="quiet-icon chat-search-trigger" type="button" :title="t('搜索对话 · Ctrl+K')" :aria-label="t('搜索对话')"
            aria-haspopup="dialog" :disabled="initializing || choosing" @click="openChatSearch"><Search /></button>
        </div>
        <ChatListItem v-for="item in activeChats" :key="item.id" :chat="item" :selected="item.id === selected"
          :running="item.id === running" :checking="item.id === appState.checking" @select="selectChat(item.id)" @menu="openThreadMenu($event, item)" />
        <details v-if="archivedChats.length" class="archived-threads" :open="archivedOpen" @toggle="archivedOpen = ($event.currentTarget as HTMLDetailsElement).open">
          <summary :aria-label="t('已归档对话')" :title="t('已归档对话')"><Archive /><span>{{ t('已归档') }}</span><ChevronDown /></summary>
          <div>
            <ChatListItem v-for="item in archivedChats" :key="item.id" :chat="item" :selected="item.id === selected"
              :running="false" :checking="false" @select="selectChat(item.id)" @menu="openThreadMenu($event, item)" />
          </div>
        </details>
      </nav>
      <div class="side-footer">
        <button class="settings-entry action" :aria-label="t('设置')" :title="t('设置')" :disabled="controlsBusy" @click="openSettings()">
          <span class="settings-entry-icon"><Settings2 /><i v-if="desktopUpdate?.stage === 'ready'" class="update-ready-dot" aria-hidden="true"></i></span>
          <strong class="settings-entry-label">{{ t('设置') }}</strong>
          <ChevronRight class="settings-entry-control" />
        </button>
      </div>
    </aside>

    <main class="main">
      <header class="topbar">
        <div class="session-heading">
          <div v-if="appState.name" class="session-path"><FolderOpen /><span>{{ appState.name }}</span><ChevronRight /><span>{{ t('对话') }}</span></div>
          <div class="session-title">
            <h1>{{ !chat?.title || chat.title === '新对话' ? t('新对话') : chat.title }}</h1>
            <button v-if="chat" class="quiet-icon" type="button" :aria-label="t('重命名对话')" :title="t('重命名对话')" @click="openRename"><PencilLine /></button>
            <span v-if="sessionStatus" class="session-status" :data-tone="sessionStatus.tone" role="status">{{ t(sessionStatus.label) }}</span>
          </div>
        </div>
        <div class="window-drag window-drag-space" aria-hidden="true" @dblclick="windowControls?.toggleMaximise()"></div>
        <div v-if="chat?.branch" class="session-actions">
          <button class="branch" type="button" :aria-label="t('复制工作区路径 · ') + chat.branch" :title="t('复制工作区路径 · ') + chat.branch" @click="copyWorkspace">
            <GitBranch /><span>{{ chat.base || t('工作区') }}</span>
          </button>
          <button class="action outline review-toggle" :aria-expanded="reviewOpen" aria-controls="changes-drawer" :aria-label="t('改动审查')"
            :title="t('改动审查')" :disabled="!!running" @click="reviewOpen ? closeReview(true) : openReview($event)"><Columns2 /><span>{{ t('改动') }}</span></button>
        </div>
        <div v-else-if="folderWorkspace" class="session-actions">
          <button class="branch" type="button" :title="t('直接编辑项目文件夹 · 点击复制路径')" :aria-label="t('复制项目文件夹路径')" @click="copyWorkspace">
            <FolderOpen /><span>{{ t('本地文件夹') }}</span>
          </button>
        </div>
        <PreviewControl v-if="browserAvailable && chat" :key="chat.id" ref="previewControl" :chat-id="chat.id" @open="openProjectPreview" @error="report" />
        <button v-if="browserAvailable" ref="browserToggle" class="action outline browser-toggle" type="button" :aria-label="t('内置浏览器')"
          :title="t('内置浏览器')" :aria-expanded="browserOpen" aria-controls="browser-drawer" @click="toggleBrowser"><Globe /></button>
        <MobileConnectionControl @disconnected="showToast('已撤销手机连接', 'success')" @error="report" />
        <WindowControls ref="windowControls" @before-close="saveReadingPosition" @error="report" />
      </header>
      <div ref="paneBody" class="body" :class="{ 'with-review': reviewOpen, 'review-expanded': reviewExpanded, 'pane-resizing': reviewResizing || browserResizing, 'with-browser': browserOpen, 'compact-panes': compactPanes }"
        :style="{ '--preferred-review-width': reviewWidth === undefined ? undefined : reviewWidth + 'px',
          '--preferred-browser-width': browserWidth === undefined ? undefined : browserWidth + 'px' }">
        <div class="chat" :inert="reviewOverlay || reviewExpanded || browserOverlay">
          <div ref="scroll" class="scroll" tabindex="0" :aria-label="t('对话内容')" @scroll.passive="markScroll"
            @wheel.passive="scrollWheel" @keydown="scrollKey" @touchmove.passive="pauseFollowing">
            <div ref="conversation" class="conversation">
              <div v-if="initializing" class="empty">
                <div class="empty-mark"><img src="/icon.png" alt=""></div><h2>{{ t('正在打开 BoltCode…') }}</h2>
              </div>
              <WorkspaceSetup v-else-if="!hasThread && (!appState.repository || !appState.model.ready)"
                :project="appState.name" :model="appState.model.ready ? appState.model.label : ''" :busy="controlsBusy || choosing"
                @folder="chooseRepository()" @models="openSettings('models', true)" />
              <div v-else-if="!hasThread" class="empty">
                <div class="empty-mark"><img src="/icon.png" alt=""></div>
                <h2>{{ t('开始一条开发对话') }}</h2>
                <p>{{ folderWorkspace ? t('构建时直接修改所选文件夹') : appState.name }}</p>
                <button class="action outline" type="button" @click="editor?.focus()"><ArrowRight /> {{ t('发送第一条消息') }}</button>
              </div>
              <ChatMessages v-else :key="chat?.id || ''" :chat-id="chat?.id || ''" :messages="chat?.messages || []" :running="currentRunning"
                :located="located"
                :streaming="currentRunning ? streaming : ''" :can-replay="!controlsBusy && !chat?.archived"
                :repair-turns="chat?.repairTurns" :repair-running="appState.checking === chat?.id ? appState.repairTurn : ''" :read-only="!!chat?.archived"
                :recovery-state="recoveryState" :resume-attachments="chat?.resumeAttachments" :can-resume="canContinue"
                :has-queue="waitingMessages.length > 0" :queue-editing="!!editingQueued"
                @repair="repairDialog?.show($event)" @resume="resume" @models="openSettings('models')"
                :can-undo="!running && !appState.checking && !chat?.merged && !chat?.archived" @undo="previewUndo" @review="openReview" @error="report" />
              <LiveCommand v-if="displayedCommand" :key="displayedCommand.toolId" :command="displayedCommand.command"
                :output="displayedCommand.output" :started-at="displayedCommand.startedAt" />
              <p v-else-if="currentRunning && phase && !streaming && !approval" class="thinking" role="status">
                <span class="typing-dots" aria-hidden="true"><i></i><i></i><i></i></span><span>{{ t(phase) }}</span>
              </p>
              <button v-if="chat?.branch && !currentRunning && !chat.merged && hasThread" class="change-card"
                :aria-expanded="reviewOpen" aria-controls="changes-drawer" :disabled="!!running" @click="openReview">
                <span class="change-icon"><Files /></span><strong>{{ t('工作区改动') }}</strong>
                <span class="change-action">{{ t('查看 Diff') }}<ChevronRight /></span>
              </button>
            </div>
          </div>
          <div class="dock">
            <Transition name="rise">
              <button v-if="!followLatest" class="action outline jump-latest" type="button" @click="jumpLatest"><ArrowDown /> {{ t('最新消息') }}</button>
            </Transition>
            <ApprovalNotice v-if="currentRunning && approval && !browserOverlay" :approval="approval" @answer="answerApproval" />
            <button v-else-if="approval && !currentRunning && activeThread" class="action outline pending-approval" type="button" @click="selectChat(activeThread.id)">
              <Terminal /> {{ activeThread.title }} {{ t('· 等待操作确认') }} <ArrowUpRight />
            </button>
            <section v-if="waitingMessages.length && !chat?.archived && !chat?.merged" class="message-queue" :aria-label="t('待发送消息')">
              <div class="message-queue-heading">
                <span aria-live="polite"><ListOrdered /> {{ t('待发送') }} <small>{{ waitingMessages.length }}</small>
                  <span v-if="queuePaused" class="muted">{{ t('队列已暂停') }}</span></span>
                <button v-if="queuePaused" type="button" class="action queue-resume" :disabled="!!running || composerBlocked || !!editingQueued"
                  @click="resumeQueue"><Play /> {{ t('继续发送') }}</button>
              </div>
              <ol>
                <li v-for="item in waitingMessages" :key="item.id" class="queued-message">
                  <template v-if="editingQueued?.id === item.id">
                    <textarea ref="queueEditor" v-model="editingQueued.text" rows="2" :aria-label="t('编辑待发送消息')"
                      @keydown.esc.stop.prevent="editingQueued = undefined"></textarea>
                    <button class="quiet-icon" type="button" :aria-label="t('保存修改')" :title="t('保存修改')" :disabled="!editingQueued.text.trim()" @click="saveQueuedEdit"><Check /></button>
                    <button class="quiet-icon" type="button" :aria-label="t('取消编辑')" :title="t('取消编辑')" @click="editingQueued = undefined"><X /></button>
                  </template>
                  <template v-else>
                    <div class="queued-content">
                      <span class="queued-text" :title="item.text">{{ item.text }}</span>
                      <span v-if="item.references.length || item.attachments?.length" class="queued-files"
                        :title="[...item.references, ...(item.attachments || []).map(file => file.name)].join('\n')">
                        <Files />{{ item.references.length + (item.attachments?.length || 0) }}</span>
                    </div>
                    <button class="quiet-icon" type="button" :aria-label="t('编辑排队消息')" :title="t('编辑排队消息')" @click="editQueued(item)"><PencilLine /></button>
                    <button class="quiet-icon" type="button" :aria-label="t('退回输入框')" :title="t('退回输入框')" :disabled="picking" @click="retractQueued(item)"><CornerUpLeft /></button>
                    <button class="quiet-icon" type="button" :aria-label="t('优先发送')" :title="running ? t('提到队首，当前轮结束后发送') : t('优先发送这条消息')"
                      :disabled="composerBlocked || !!editingQueued" @click="prioritizeQueued(item)"><ArrowUp /></button>
                  </template>
                </li>
              </ol>
            </section>
            <div v-if="chat?.archived" class="composer archive-state"><Archive /> {{ t('已归档') }}
              <button class="action outline" type="button" :disabled="controlsBusy" @click="setArchived(chat, false)"><ArchiveRestore /> {{ t('移出归档') }}</button>
            </div>
            <form v-else-if="!chat?.merged" class="composer" @submit.prevent="submit()">
              <FileMentions ref="fileMentions" :editor="editor" :chat-id="selected" :repository="appState.repository" :selected="references"
                @pick="addReference" />
              <ul v-if="references.length" class="reference-chips" :aria-label="t('本轮引用的文件')">
                <li v-for="path in references" :key="path" :title="path"><FileCode2 /><span>{{ path }}</span>
                  <button type="button" :aria-label="t('移除引用 ') + path" @click="removeReference(path)"><X /></button>
                </li>
              </ul>
              <ul v-if="attachments.length" class="reference-chips" :aria-label="t('本轮附件')">
                <li v-for="file in attachments" :key="file.id" :title="file.name"><Paperclip /><span>{{ file.name }}</span>
                  <button type="button" :aria-label="t('移除附件 ') + file.name" @click="removeAttachment(file.id)"><X /></button>
                </li>
              </ul>
              <textarea ref="editor" v-model="prompt" rows="2" :aria-label="t('给 BoltCode 发消息')" :placeholder="t('描述你想做的改动…')"
                :disabled="initializing || preparing" aria-autocomplete="list" aria-haspopup="listbox"
                :aria-controls="fileMentions?.open ? 'reference-options' : undefined"
                :aria-activedescendant="fileMentions?.open && fileMentions.hasOptions() ? 'reference-option-' + fileMentions.active : undefined"
                @input="onEditorInput" @click="fileMentions?.update()" @blur="fileMentions?.dismiss()"
                @keyup.left="fileMentions?.update()" @keyup.right="fileMentions?.update()" @keydown="editorKey"></textarea>
              <div class="tools">
                <div class="composer-controls">
                  <label class="select-control mode"><Settings2 class="mode-icon" aria-hidden="true" /><select v-model="mode" class="menu-select" :aria-label="t('开发模式')" @change="rememberMode">
                    <option value="build">{{ t('构建') }}</option><option value="plan">{{ t('计划') }}</option><option value="ask">{{ t('问答') }}</option>
                  </select><ChevronDown class="select-chevron" aria-hidden="true" /></label>
                  <button class="mention-toggle" type="button" :aria-label="t('引用工作区文件')" :title="t('引用工作区文件 · @')"
                    :aria-expanded="fileMentions?.open || false" :disabled="!appState.repository || initializing || references.length >= 6"
                    @click="insertReferenceTrigger"><AtSign /></button>
                  <button v-if="browserAvailable" class="mention-toggle" type="button" :aria-label="t('授权 Agent 使用浏览器与桌面')" :title="t('授权 Agent 使用浏览器与桌面')"
                    :disabled="controlsBusy" @click="openDesktopTools"><Monitor /></button>
                  <button class="mention-toggle" type="button" :aria-label="t('添加附件')" :title="t('添加图片、文档、表格或视频')"
                    :disabled="picking || composerBlocked || attachments.length >= 4" @click="addAttachments"><Paperclip /></button>
                  <details v-if="chat && (!controlsBusy || (managing && removalTarget?.kind === 'memory'))"
                    ref="memoryMenu" class="workspace-memory-menu" @toggle.self="loadWorkspaceMemory()">
                    <summary class="mention-toggle" :aria-label="t('工作区记忆')" :title="t('工作区记忆')" aria-controls="workspace-memory-panel"><History /></summary>
                    <section id="workspace-memory-panel" class="workspace-memory-popover" aria-labelledby="workspace-memory-heading">
                      <header class="workspace-memory-header">
                        <History aria-hidden="true" /><h2 id="workspace-memory-heading">{{ t('工作区记忆') }}</h2>
                        <button class="quiet-icon" type="button" :aria-label="t('关闭工作区记忆')" :title="t('关闭')" @click="closeWorkspaceMemory(true)"><X /></button>
                      </header>
                      <p v-if="memoryError" class="memory-empty" role="status">{{ t(memoryError) }}</p>
                      <p v-else-if="!workspaceMemory" class="memory-empty" role="status">{{ t('正在读取记忆…') }}</p>
                      <p v-else-if="!workspaceMemory.facts?.length && !workspaceMemory.checks?.length && !workspaceMemory.toolLessons?.length && !workspaceMemory.browserRecipes?.length && !workspaceMemory.notes?.length"
                        class="memory-empty">{{ t('暂无项目经验或对话笔记。') }}</p>
                      <WorkspaceMemoryList v-else :memory="workspaceMemory" editable @delete="confirmMemoryRemoval" />
                    </section>
                  </details>
                  <ModelPicker v-if="appState.models.length" ref="modelPicker" :model="appState.model" :groups="modelGroups" :disabled="controlsBusy"
                    @select="changeModel" @opened="modelPickerOpened" />
                  <button v-else type="button" class="model-label" :disabled="controlsBusy" @click="openSettings('models')">
                    <span>{{ t('配置模型') }}</span><ChevronDown />
                  </button>
                  <label v-if="appState.model.ready && appState.model.reasoningSupported" class="select-control effort-select">
                    <BrainCircuit class="mode-icon" aria-hidden="true" />
                    <select class="menu-select" :aria-label="t('思维强度')" :title="t('思维强度')" :value="appState.model.reasoningEffort || 'auto'"
                      :disabled="controlsBusy" @change="changeReasoningEffort">
                      <option value="auto">{{ t('默认') }}</option><option value="low">{{ t('低') }}</option><option value="medium">{{ t('中') }}</option>
                      <option value="high">{{ t('高') }}</option><option value="xhigh">{{ t('超高') }}</option>
                    </select><ChevronDown class="select-chevron" aria-hidden="true" />
                  </label>
                  <button v-if="appState.repository" class="access-toggle" type="button" :aria-pressed="appState.fullAccess"
                    :disabled="controlsBusy || choosing"
                    :aria-label="t(appState.fullAccess ? '完全访问' : '限制访问')"
                    :title="appState.fullAccess ? t('切回限制访问') : t('常规命令逐条确认')" @click="toggleAccess">
                    <ShieldAlert v-if="appState.fullAccess" /><Shield v-else />
                    <span>{{ appState.fullAccess ? t('完全访问') : t('限制访问') }}</span>
                  </button>
                </div>
                <div class="send-actions">
                  <button v-if="currentRunning" class="send stop" type="button" :disabled="stopped" :aria-label="t('停止')" :title="t('停止')" @click="stop"><Square /></button>
                  <button v-if="!currentRunning || prompt.trim() || attachments.length" class="send" type="submit" :disabled="(!prompt.trim() && !attachments.length) || composerBlocked || picking"
                    :aria-label="willQueue ? t('加入发送队列') : t('发送消息')"
                    :title="willQueue ? t('Enter 加入队列 · Shift+Enter 换行') : t('Enter 发送 · Shift+Enter 换行')"><ArrowUp /></button>
                </div>
              </div>
            </form>
            <div v-else class="composer resolved"><CircleCheck /> {{ t('已合并到') }} {{ chat.base }} <button class="action outline" @click="newChat"><Plus /> {{ t('新对话') }}</button></div>
          </div>
        </div>

        <Transition name="veil">
          <button v-if="reviewOverlay || browserOverlay" class="drawer-scrim" type="button" :aria-label="t('返回对话')"
            @click="browserOverlay ? closeBrowser() : closeReview(true)"></button>
        </Transition>
        <Transition name="drawer">
          <ReviewPanel v-if="chat?.branch" v-show="reviewOpen" :key="chat.id" :open="reviewOpen" :revision="reviewRevision"
            :chat-id="chat.id" :merged="chat.merged" :archived="!!chat.archived" :expanded="reviewExpanded"
            :project-checks="appState.projectChecks" :check-run-id="appState.checkRunId" :check-progress="checkProgress"
            :agent-busy="!!running" @configure="openProjectSettings"
            @close="closeReview(true)" @expand="reviewExpanded = !reviewExpanded" @merged="refresh().catch(report)" @repair="repairDialog?.show()" />
        </Transition>
        <PaneDivider v-if="reviewOpen && !reviewExpanded" v-model="reviewWidth" panel-id="changes-drawer" :label="t('调整改动审查宽度')"
          :min-width="320" :remaining-width="reviewOverlay ? 24 : 320" @resizing="reviewResizing = $event" @save="savePaneWidth('review-width', reviewWidth)" />
        <BrowserPanel ref="browserPanel" v-if="browserAvailable" v-model:scope="browserView" :open="browserOpen" :agent-ready="agentBrowserReady"
          :agent-run="browserRun" :can-stop="browserOverlay && !!running && !stopped" @close="closeBrowser()" @stop="stop">
          <ApprovalNotice v-if="browserOverlay && approval && currentRunning" :approval="approval" @answer="answerApproval" />
        </BrowserPanel>
        <PaneDivider v-if="browserOpen" v-model="browserWidth" class="browser-divider" panel-id="browser-drawer" :label="t('调整浏览器宽度')"
          :min-width="325" :remaining-width="browserOverlay ? 24 : 320" @resizing="browserResizing = $event" @save="savePaneWidth('browser-width', browserWidth)" />
      </div>
    </main>
    <ChatSearch ref="chatSearch" :project="appState.repository" :name="appState.name" @select="openSearchHit($event).catch(report)" />
    <SettingsDialog ref="settings" :state="appState" :rules="projectRules" :appearance="appearance" :update="desktopUpdate" :update-blocked="controlsBusy"
      @saved="modelSaved()" @model-ready="modelSaved(true)" @access="toggleAccess" @archive="archiveProject" @appearance="saveAppearance" />
    <UndoDialog ref="undoDialog" @restored="undoRestored" />
    <RepairComparisonDialog v-if="chat?.branch" :key="chat.id" ref="repairDialog" :chat-id="chat.id"
      :check-run-id="appState.checkRunId" :busy="controlsBusy" :archived="!!chat.archived" @configure="openProjectSettings" />
    <DesktopToolsDialog ref="desktopTools" />
    <Transition name="menu">
      <div v-if="threadMenu" ref="threadMenuElement" class="thread-menu" role="menu" :aria-label="threadMenu.chat.title"
        :style="{ left: threadMenu.x + 'px', top: threadMenu.y + 'px' }" @keydown="threadMenuKey">
        <button type="button" role="menuitem" :disabled="controlsBusy" @click="setArchived(threadMenu.chat, !threadMenu.chat.archived)">
          <ArchiveRestore v-if="threadMenu.chat.archived" /><Archive v-else />
          {{ threadMenu.chat.archived ? t('移出归档') : t('归档') }}
        </button>
        <button class="destructive" type="button" role="menuitem" :disabled="controlsBusy" @click="confirmChatRemoval(threadMenu.chat)">
          <Trash2 /> {{ t('删除') }}
        </button>
      </div>
    </Transition>
    <dialog ref="removalDialog" class="settings-dialog removal-dialog" aria-labelledby="removal-title" aria-describedby="removal-detail"
      @cancel="managing && $event.preventDefault()" @close="afterDialogExit($event, () => { removalTarget = undefined })">
      <form v-if="removalTarget" @submit.prevent="removeRecords">
        <h2 id="removal-title"><Trash2 /> {{ t('{0}？', t(removalAction)) }}</h2>
        <div id="removal-detail">
          <p><strong>{{ removalTarget.name }}</strong></p>
          <p v-if="removalTarget.kind === 'chat'" class="muted">{{ t('对话、草稿和相关记忆会永久删除。Git 工作区文件会保留。') }}</p>
          <p v-else-if="removalTarget.kind === 'memory'" class="muted">
            {{ removalTarget.projectWide ? t('此项目的后续对话将停止召回这条记忆。') : t('此对话后续将停止召回这条笔记。') }}{{ t('已有对话和当时的引用记录会保留。') }}
          </p>
          <p v-else class="muted">{{ t('项目会从列表移除。磁盘上的项目和工作区文件会保留。') }}</p>
        </div>
        <label v-if="removalTarget.kind === 'project'" class="removal-option">
          <input v-model="deleteProjectRecords" type="checkbox" :disabled="managing">
          {{ t('同时永久删除此项目的对话、草稿和项目设置') }}
        </label>
        <p v-if="removalError" class="failure" role="alert">{{ t(removalError) }}</p>
        <div class="actions">
          <button class="action outline" type="button" autofocus :disabled="managing" @click="removalDialog?.close()">{{ t('取消') }}</button>
          <button class="action destructive-action" type="submit" :disabled="controlsBusy || choosing">
            {{ t(removalAction) }}
          </button>
        </div>
      </form>
    </dialog>
    <dialog ref="accessDialog" class="settings-dialog access-dialog" aria-labelledby="access-title" aria-describedby="access-detail"
      @cancel="updatingAccess && $event.preventDefault()">
      <form @submit.prevent="setAccess(true)">
        <h2 id="access-title"><ShieldAlert /> {{ t('启用完全访问？') }}</h2>
        <div id="access-detail">
          <p>{{ t('常规命令将以你的 Windows 用户权限直接执行，可以访问当前工作区之外的文件。') }}</p>
          <p class="muted">{{ t('此授权会为当前项目保存，重启后继续生效。已识别的高风险命令和 Git 提交仍需确认。') }}</p>
        </div>
        <div class="actions">
          <button class="action outline" type="button" autofocus :disabled="updatingAccess" @click="accessDialog?.close()">{{ t('取消') }}</button>
          <button class="action primary" type="submit" :disabled="updatingAccess">{{ t('允许完全访问') }}</button>
        </div>
      </form>
    </dialog>
    <dialog ref="renameDialog" class="settings-dialog rename-dialog">
      <form @submit.prevent="saveRename">
        <header><h2>{{ t('重命名对话') }}</h2><button class="icon-button" type="button" :aria-label="t('关闭')" @click="renameDialog?.close()"><X /></button></header>
        <label>{{ t('名称') }}<input v-model.trim="renameTitle" required maxlength="100" autofocus></label>
        <p v-if="renameError" class="failure" role="alert">{{ t(renameError) }}</p>
        <button class="action primary settings-save" :disabled="renaming">{{ t('保存') }}</button>
      </form>
    </dialog>
  </div>
  <div class="toast-layer" role="status" aria-atomic="true">
    <Transition name="toast">
      <div v-if="toast" class="toast" :data-kind="toast.kind">
        <CircleAlert v-if="toast.kind === 'error'" aria-hidden="true" />
        <CircleCheck v-else-if="toast.kind === 'success'" aria-hidden="true" />
        <Info v-else aria-hidden="true" />
        <span>{{ translateNotice(toast.text) }}</span>
      </div>
    </Transition>
  </div>
</template>
