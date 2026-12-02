<script setup lang="ts">
import { t } from './i18n'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { ArrowLeft, ArrowRight, Globe, RotateCw, Square, X } from '@lucide/vue'
import { browserNative, native } from './native'

interface BrowserState {
  url: string
  back: boolean
  forward: boolean
  loading: boolean
  error: string
  agentControl: boolean
}

const props = defineProps<{ open: boolean; agentReady: boolean; agentRun: string; canStop: boolean }>()
const scope = defineModel<'manual' | 'agent'>('scope', { required: true })
const emit = defineEmits<{ close: []; stop: [] }>()
const address = ref<HTMLInputElement>()
const viewport = ref<HTMLElement>()
const state = ref<BrowserState>()
const draft = ref('')
const problem = ref('')
const ready = ref(false)
const actionPending = ref(false)
const controlled = computed(() => scope.value === 'agent' && !!props.agentRun && state.value?.agentControl !== false)
let edited = false
let attached = false
let syncing = false
let syncAgain = false
let firstOpen = true
let previewURL = ''
function openPreview(url: string) {
  previewURL = url
  void sync()
}
defineExpose({ openPreview })
let poll: ReturnType<typeof setInterval> | undefined
let sizeObserver: ResizeObserver | undefined
let dialogObserver: MutationObserver | undefined

function update(next: BrowserState) {
  const changedAddress = next.url !== state.value?.url
  state.value = next
  if (changedAddress && !edited) draft.value = next.url
}

function focusAddress() {
  address.value?.focus({ preventScroll: true })
  address.value?.select()
}

async function sync() {
  const show = props.open && !document.hidden && !document.querySelector('dialog[open]')
  if (!show && !attached) return
  if (syncing || actionPending.value) {
    syncAgain = true
    return
  }
  const rect = show ? viewport.value?.getBoundingClientRect() : undefined
  const scale = window.devicePixelRatio
  const x = rect ? Math.ceil(rect.left * scale) : 0
  const y = rect ? Math.ceil(rect.top * scale) : 0
  const width = rect ? Math.max(0, Math.floor(rect.right * scale) - x) : 0
  const height = rect ? Math.max(0, Math.floor(rect.bottom * scale) - y) : 0
  const view = scope.value
  syncing = true
  try {
    const next = await browserNative<BrowserState>('Layout', x, y, width, height, view)
    attached = Boolean(width && height)
    if (view !== scope.value) return
    update(next)
    if (attached && !ready.value) problem.value = ''
    if (attached) ready.value = true
    if (attached && props.open && view === 'manual' && previewURL) {
      const url = previewURL
      previewURL = ''
      await run('Navigate', url)
    }
    if (attached && props.open && firstOpen) {
      firstOpen = false
      if (document.activeElement === document.body) focusAddress()
    }
  } catch (cause) {
    if (view !== scope.value) return
    ready.value = false
    problem.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    syncing = false
    if (syncAgain) {
      syncAgain = false
      void sync()
    }
  }
}

async function run(method: 'Navigate' | 'Move', value: string) {
  if (!ready.value || actionPending.value || controlled.value) return
  const view = scope.value
  actionPending.value = true
  problem.value = ''
  try {
    const next = await browserNative<BrowserState>(method, value, view)
    if (view === scope.value) update(next)
  }
  catch (cause) { problem.value = cause instanceof Error ? cause.message : String(cause) }
  finally {
    actionPending.value = false
    void sync()
  }
}

async function changeControl() {
  if (!props.agentRun || actionPending.value || !ready.value) return
  actionPending.value = true
  problem.value = ''
  try { await native('SetBrowserTakeover', props.agentRun, controlled.value) }
  catch (cause) { problem.value = cause instanceof Error ? cause.message : String(cause) }
  finally {
    actionPending.value = false
    void sync()
  }
}

function navigate() {
  const input = draft.value.trim()
  if (!input || !ready.value) return
  // A bare domain or local development address is valid in the address bar.
  const url = /^(?:localhost|127\.0\.0\.1|\[::1\])(?=[:/]|$)/i.test(input) ? `http://${input}`
    : input.includes('://') || /^[a-z][a-z\d+.-]*:(?!\d)/i.test(input) ? input : `https://${input}`
  edited = false
  void run('Navigate', url)
}

watch(() => props.open, (open) => {
  clearInterval(poll)
  if (!open) previewURL = ''
  if (open) {
    poll = setInterval(sync, 350)
    void nextTick(() => { if (props.open && !controlled.value) focusAddress() })
  }
  void sync()
}, { flush: 'post' })

watch(scope, () => {
  edited = false
  state.value = undefined
  draft.value = ''
  problem.value = ''
  ready.value = false
  void sync()
}, { flush: 'post' })

onMounted(() => {
  sizeObserver = new ResizeObserver(sync)
  if (viewport.value) sizeObserver.observe(viewport.value)
  dialogObserver = new MutationObserver((records) => {
    if (records.some(({ target }) => target instanceof HTMLDialogElement)) void sync()
  })
  dialogObserver.observe(document.body, { subtree: true, attributes: true, attributeFilter: ['open'] })
  window.addEventListener('resize', sync)
  document.addEventListener('visibilitychange', sync)
})

onUnmounted(() => {
  clearInterval(poll)
  sizeObserver?.disconnect()
  dialogObserver?.disconnect()
  window.removeEventListener('resize', sync)
  document.removeEventListener('visibilitychange', sync)
})
</script>

<template>
  <aside v-show="open" id="browser-drawer" class="browser-panel" :aria-label="t('内置浏览器')">
    <header class="browser-heading">
      <div><Globe /><strong>{{ scope === 'agent' ? t('Agent 浏览器') : t('浏览器') }}</strong></div>
      <div class="browser-session-actions">
        <button v-if="agentReady" class="action outline" type="button" :disabled="actionPending"
          @click="scope = scope === 'manual' ? 'agent' : 'manual'">{{ scope === 'manual' ? t('查看 Agent') : t('手动浏览') }}</button>
        <button v-if="scope === 'agent' && agentRun" class="action outline" type="button" :disabled="!ready || actionPending"
          @click="changeControl">{{ controlled ? t('接管') : t('交回 Agent') }}</button>
        <button v-if="canStop" class="quiet-icon" type="button" :title="t('停止任务')" :aria-label="t('停止任务')" @click="emit('stop')"><Square /></button>
        <button class="quiet-icon" type="button" :title="t('收起浏览器')" :aria-label="t('收起浏览器')" @click="emit('close')"><X /></button>
      </div>
    </header>
    <form class="browser-toolbar" @submit.prevent="navigate">
      <button class="quiet-icon" type="button" :aria-label="t('后退')" :title="t('后退')" :disabled="!ready || controlled || actionPending || !state?.back" @click="run('Move', 'back')"><ArrowLeft /></button>
      <button class="quiet-icon" type="button" :aria-label="t('前进')" :title="t('前进')" :disabled="!ready || controlled || actionPending || !state?.forward" @click="run('Move', 'forward')"><ArrowRight /></button>
      <button class="quiet-icon" type="button" :aria-label="state?.loading ? t('停止加载') : t('刷新')" :title="state?.loading ? t('停止加载') : t('刷新')"
        :disabled="!ready || controlled || actionPending || (!state?.url && !state?.loading)" @click="run('Move', state?.loading ? 'stop' : 'reload')"><Square v-if="state?.loading" /><RotateCw v-else /></button>
      <input ref="address" v-model="draft" type="text" inputmode="url" autocomplete="off" spellcheck="false" :aria-label="t('网址')"
        :placeholder="t('输入网址')" :readonly="controlled" @input="edited = true" />
      <button class="quiet-icon browser-go" type="submit" :aria-label="t('打开网页')" :title="t('打开网页')" :disabled="!ready || controlled || actionPending || !draft.trim()"><ArrowRight /></button>
    </form>
    <slot />
    <p v-if="problem || state?.error" class="browser-problem" role="alert">{{ t(problem || state?.error || '') }}</p>
    <div ref="viewport" class="browser-viewport" :aria-busy="state?.loading || (!ready && !problem)">
      <div v-if="!state?.url" class="browser-empty">
        <Globe aria-hidden="true" />
        <span v-if="!ready && !problem">{{ t('正在启动浏览器…') }}</span>
      </div>
    </div>
  </aside>
</template>
