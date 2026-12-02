<script setup lang="ts">
import { t } from './i18n'
import { computed, onMounted, ref } from 'vue'
import { ExternalLink, Radio, RefreshCw, Square, X } from '@lucide/vue'
import { native } from './native'

interface Preview { state: 'starting' | 'ready' | 'exited' | 'stopped'; url?: string; command?: string; output?: string; detail?: string }
const props = defineProps<{ chatId: string }>()
const emit = defineEmits<{ open: [url: string]; error: [cause: unknown] }>()
const info = ref<Preview>()
const dialog = ref<HTMLDialogElement>()
const busy = ref(false)
const label = computed(() => ({ starting: '预览启动中', ready: '项目预览', exited: '预览已退出', stopped: '' })[info.value?.state ?? 'stopped'])
let generation = 0

async function refresh() {
  const version = ++generation
  try {
    const result = await native<Preview>('PreviewStatus', props.chatId)
    if (version !== generation) return
    info.value = result
    if (result.state === 'stopped') dialog.value?.close()
  } catch (cause) { emit('error', cause) }
}

async function stop() {
  busy.value = true
  try { await native('StopPreview', props.chatId); await refresh() }
  catch (cause) { emit('error', cause) }
  finally { busy.value = false }
}

function show() {
  dialog.value?.showModal()
  void refresh()
}
function openPage() {
  if (info.value?.url) { dialog.value?.close(); emit('open', info.value.url) }
}

onMounted(refresh)
defineExpose({ refresh })
</script>

<template>
  <button v-if="label" class="action outline" type="button" :title="t(label)" aria-haspopup="dialog" @click="show"><Radio />{{ t(label) }}</button>
  <dialog ref="dialog" class="settings-dialog preview-dialog" aria-labelledby="preview-title">
    <header><h2 id="preview-title"><Radio /> {{ t('项目预览') }}</h2><button class="quiet-icon" type="button" :aria-label="t('关闭')" @click="dialog?.close()"><X /></button></header>
    <p class="preview-address">{{ info?.url }}</p>
    <code>{{ info?.command }}</code>
    <pre v-if="info?.output">{{ info.output }}</pre>
    <p v-if="info?.detail" class="muted">{{ info.detail }}</p>
    <div class="actions">
      <button class="quiet-icon" type="button" :aria-label="t('刷新输出')" :title="t('刷新输出')" @click="refresh"><RefreshCw /></button>
      <button class="action outline" type="button" :disabled="busy" @click="stop"><Square />{{ info?.state === 'exited' ? t('清除') : t('停止预览') }}</button>
      <button class="action primary" type="button" :disabled="info?.state !== 'ready'" @click="openPage"><ExternalLink />{{ t('打开页面') }}</button>
    </div>
  </dialog>
</template>

<style scoped>
.preview-dialog { max-width: min(34rem, 90vw); }
.preview-dialog header, .preview-dialog h2 { display: flex; align-items: center; gap: .5rem; }
.preview-dialog header { justify-content: space-between; }
.preview-address { font-variant-numeric: tabular-nums; }
.preview-dialog pre, .preview-dialog code { white-space: pre-wrap; overflow-wrap: anywhere; }
.preview-dialog pre { max-height: 14rem; overflow: auto; font-size: .85em; }
</style>
