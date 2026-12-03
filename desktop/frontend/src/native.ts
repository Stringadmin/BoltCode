export type PlanStep = { content: string; status: string }

interface ToolRecovery {
  from?: string
  original?: string
  outcome?: 'succeeded' | 'failed' | 'denied' | 'interrupted'
}

export interface TurnTiming {
  preparationMs: number
  modelMs: number
  firstTextMs?: number
  modelRounds: number
  toolsMs: number
  approvalMs?: number
  contextMs?: number
  otherMs?: number
}

export interface Message {
  recovery?: ToolRecovery
  plan?: PlanStep[]
  recovered?: boolean
  pendingTools?: number
  role: 'user' | 'assistant' | 'tool' | 'error' | 'browser_check'
  text: string
  browserCheck?: BrowserCheck
  queueId?: string
  continuation?: boolean
  detail?: string
  failed?: boolean
  errorKind?: string
  output?: string
  progress?: boolean
  durationMs?: number
  timing?: TurnTiming
  references?: string[]
  attachments?: Attachment[]
  projectRules?: string[]
  workspaceMemory?: WorkspaceMemory
  turnId?: string
  undoable?: boolean
  undone?: boolean
  turnResult?: { webRequestErrors?: number; webPassed?: number; webFailed?: number; webErrors?: number; files: number; folder?: boolean; skipped?: number; status: string; passed: number; failed: number; pending: number }
}

export interface BrowserCheckResult {
  screenshot?: string
  captureError?: string
  status: 'passed' | 'failed' | 'error'
  steps: { status: 'passed' | 'failed' | 'error'; detail?: string }[]
  error?: string
  at: string
}

export interface BrowserCheck {
  id: string
  url: string
  steps: { action: 'fill' | 'click' | 'reload' | 'assert_value' | 'assert_text'; selector?: string; value?: string }[]
  first: BrowserCheckResult
  latest?: BrowserCheckResult
}

export interface Chat {
  id: string
  title: string
  base: string
  branch: string
  merged: boolean
  folderWorkspace?: boolean
  archived?: boolean
  runState?: 'running' | 'interrupted' | 'failed' | 'done'
  runMode?: string
  resumeAttachments?: number
  messages: Message[] | null
  repairTurns?: Record<string, RepairTurnStatus>
}

export interface ChatSearchHit {
  chatId: string
  title: string
  archived: boolean
  turn: number
  kind: 'title' | 'user' | 'reply'
  before: string
  match: string
  after: string
}

export interface ChatSearchResult { hits: ChatSearchHit[]; limited: boolean }

export interface Approval {
  id: string
  command: string
  original?: string
  kind?: 'shell_correction' | 'preview_start' | 'browser' | 'browser_access' | 'browser_verify' | 'desktop'
}

export interface DesktopWindow { id: string; title: string }
export type BrowserPermission = 'ask' | 'allow' | 'off'
export interface DesktopAccess { available: boolean; browser: BrowserPermission; window: DesktopWindow }
export interface Attachment { id: string; name: string; kind: string; size: number }

export interface Model {
  id: string
  channelId?: string
  label: string
  provider: string
  name: string
  baseURL: string
  ready: boolean
  hasKey: boolean
  contextWindow?: number
  reasoningEffort?: 'auto' | 'low' | 'medium' | 'high' | 'xhigh'
  reasoningSupported?: boolean
}

export type ReasoningEffort = NonNullable<Model['reasoningEffort']>

export interface ModelChannel {
  id: string
  label: string
  provider: string
  baseURL: string
  hasKey: boolean
}

export interface ModelProbe {
  latencyMs: number
  kind?: string
  detail?: string
}

export interface Provider {
  id: string
  label: string
  baseURL: string
  custom: boolean
}

export interface Repository {
  path: string
  name: string
}

export interface State {
  repository: string
  folderWorkspace: boolean
  name: string
  chats: Chat[]
  running: string
  browserRun?: string
  agentBrowser?: boolean
  checking: string
  backgroundChecking: boolean
  checkRunId: string
  repairTurn?: string
  projectChecks: ProjectChecks
  approval?: Approval
  model: Model
  models: Model[]
  modelChannels: ModelChannel[]
  fullAccess: boolean
  recent: Repository[]
  archivedProjects: Repository[]
  providers: Provider[]
}

export interface ReviewFile {
  path: string
  added: number
  deleted: number
  binary?: boolean
}

export interface Review {
  token: string
  files: ReviewFile[]
  base: string
  verification: Verification
}

export interface ReviewOpening extends Review {
  selected: string
  patch: string
  patchError?: string
}

export interface ProjectChecks {
  quick?: string
  build?: string
  test: string
  typecheck: string
}

export interface LessonDetail {
  hinted: number
  succeeded: number
  failed: number
  denied: number
  interrupted: number
  recordedAt: string
  sourceTitle?: string
  failure?: string
  repair?: string
  lastOutcome?: string
  lastAt?: string
  original?: string
  command?: string
}

export interface WorkspaceMemory {
  lessonDetails?: Record<string, LessonDetail>
  browserRecipes?: { id: string; route: string; count: number; verifiedAt: string }[]
  facts?: { key: string; value: string; source: string; version: string; firstSeen?: string }[]
  checks?: { id: string; tree: string; finishedAt: string }[]
  toolLessons?: { tool: string; kind: string; field?: string; type?: string }[]
  toolLessonIds?: string[]
  notes?: { id?: string; kind: string; label?: string; value: string }[]
}

export interface CheckResult {
  command: string
  status: string
  exitCode?: number
  durationMs: number
  finishedAt: string
  output: string
}

export type CheckMode = 'background' | 'worktree' | 'go' | 'go-full'

export interface CheckState {
  id: string
  command: string
  status: string
  result?: CheckResult
  goScope?: { mode: 'affected' | 'full' | 'project'; reason?: string; packages?: string[]; analysisMs?: number }
}

export interface Verification {
  checks: CheckState[]
  running: boolean
  changed: boolean
  background?: boolean
  goAvailable?: boolean
  goCheck?: CheckState
}

export interface RepairSide {
  tree: string
  preparation?: CheckResult
  test?: CheckResult
  error?: string
}

export interface RepairTurnStatus {
  status?: string
  summary?: string
}

export interface RepairComparison {
  turnId: string
  command: string
  build?: string
  expectedFailure?: string
  before: RepairSide
  after: RepairSide
  status: string
  summary: string
}

export interface RepairView {
  turns: { id: string; title: string }[]
  selected: string
  command: string
  build?: string
  running: string
  evidence?: RepairComparison
}

export interface UndoPreview {
  files: { path: string; action: string; block?: string; restored?: boolean }[]
  allowed: boolean
  alreadyRestored: boolean
  partial?: boolean
}

export interface FolderChangeDetail {
  before: string
  after: string
  beforeExists: boolean
  afterExists: boolean
  binary: boolean
  truncated: boolean
}

export interface TurnEvent {
  recovery?: ToolRecovery
  plan?: PlanStep[]
  checkRunId?: string
  repairTurn?: string
  background?: boolean
  queueId?: string
  chatId: string
  toolId?: string
  kind: 'started' | 'finished' | 'phase' | 'text_delta' | 'text_reset' | 'text' | 'tool_started' | 'tool_finished' | 'confirm' | 'confirmed' |
    'checks_started' | 'checks_progress' | 'checks_finished' | 'preview_changed' | 'browser_started' | 'browser_check' | 'plan_updated' | 'command_output'
  browserCheck?: BrowserCheck
  text?: string
  detail?: string
  failed?: boolean
  output?: string
  progress?: boolean
  durationMs?: number
  timing?: TurnTiming
  prompt?: Approval
  projectRules?: string[]
  workspaceMemory?: WorkspaceMemory
}

interface Runtime {
  Call: { ByName(name: string, ...args: unknown[]): Promise<unknown> }
  Events: { On<T>(name: string, listener: (event: { data: T }) => void): () => void }
  Clipboard: { SetText(text: string): Promise<void> }
  Browser: { OpenURL(url: string): Promise<void> }
  Window: {
    Close(): Promise<void>
    Minimise(): Promise<void>
    ToggleMaximise(): Promise<void>
    IsMaximised(): Promise<boolean>
  }
}

const runtimePath = '/wails/runtime.js'
let runtime: Promise<Runtime> | undefined

export function desktopRuntime(): Promise<Runtime> {
  runtime ??= import(/* @vite-ignore */ runtimePath) as Promise<Runtime>
  return runtime
}

export async function native<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await desktopRuntime()
  return Call.ByName('github.com/Stringadmin/BoltCode/desktop/workbench.Service.' + method, ...args) as Promise<T>
}

export async function browserNative<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await desktopRuntime()
  return Call.ByName('github.com/Stringadmin/BoltCode/desktop/automation.BrowserDock.' + method, ...args) as Promise<T>
}

export async function subscribe(listener: (event: TurnEvent) => void) {
  const { Events } = await desktopRuntime()
  return Events.On<TurnEvent>('boltcode:turn', ({ data }) => listener(data))
}

export interface MobileRequest { id: string; op: 'send' | 'stop' | 'resume'; chatId: string; text: string }
export interface MobileLink { code: string; host: string; qr: string }
export interface MobileStatus { host: string; seen: boolean; online: boolean }

export async function mobileNative<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await desktopRuntime()
  return Call.ByName('github.com/Stringadmin/BoltCode/desktop/mobile.Service.' + method, ...args) as Promise<T>
}

export async function subscribeMobile(listener: (event: MobileRequest) => void) {
  const { Events } = await desktopRuntime()
  return Events.On<MobileRequest>('boltcode:mobile', ({ data }) => listener(data))
}

export async function subscribeMobileLink(listener: () => void) {
  const { Events } = await desktopRuntime()
  return Events.On('boltcode:mobile-link', listener)
}

export interface UpdatePreferences { automatic: boolean; source: 'github' | 'china' }
export interface UpdateState {
  revision: number; current: string; stage: 'idle' | 'checking' | 'current' | 'available' | 'downloading' | 'ready' | 'installing' | 'error'
  latest?: string; releaseUrl: string; lastChecked?: string; error?: string; written?: number; total?: number; route?: 'github' | 'china' | 'cache'
  supported: boolean; preview: boolean; preferences: UpdatePreferences
}

export async function updateNative<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await desktopRuntime()
  return Call.ByName('github.com/Stringadmin/BoltCode/desktop/updates.Service.' + method, ...args) as Promise<T>
}

export async function subscribeUpdates(listener: (state: UpdateState) => void) {
  const { Events } = await desktopRuntime()
  return Events.On<UpdateState>('boltcode:update', ({ data }) => listener(data))
}

export async function copyText(text: string) {
  const { Clipboard } = await desktopRuntime()
  await Clipboard.SetText(text)
}
