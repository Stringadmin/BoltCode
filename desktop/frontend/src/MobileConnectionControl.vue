<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Smartphone, Unplug, X } from '@lucide/vue'
import { t } from './i18n'
import { mobileNative, subscribeMobileLink, type MobileStatus } from './native'

const emit = defineEmits<{ disconnected: []; error: [cause: unknown] }>()
const status = ref<MobileStatus>()
const dialog = ref<HTMLDialogElement>()
const busy = ref(false)
const caption = computed(() => status.value?.online ? '手机在线' : status.value?.seen ? '手机暂离' : '等待手机连接')
let polling: ReturnType<typeof setTimeout> | undefined
let unbind: (() => void) | undefined
let disposed = false
let revision = 0

async function refresh() {
  const requested = ++revision
  clearTimeout(polling)
  try {
    const snapshot = await mobileNative<MobileStatus>('Status')
    if (disposed || requested !== revision) return
    status.value = snapshot
    if (!snapshot.host) dialog.value?.close()
  } catch {
    // Keep the revoke action available while the desktop bridge reconnects.
  }
  if (!disposed && requested === revision && status.value?.host) polling = setTimeout(refresh, 1800)
}

async function disconnect() {
  if (busy.value) return
  busy.value = true
  try {
    await mobileNative('Stop')
    await refresh()
    dialog.value?.close()
    emit('disconnected')
  } catch (cause) {
    emit('error', cause)
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  const unsubscribe = await subscribeMobileLink(refresh).catch(() => undefined)
  if (disposed) unsubscribe?.()
  else {
    unbind = unsubscribe
    void refresh()
  }
})

onBeforeUnmount(() => {
  disposed = true
  clearTimeout(polling)
  unbind?.()
})
</script>

<template>
  <button v-if="status?.host" class="action outline mobile-connection-toggle" type="button" :title="t(caption)" :aria-label="t(caption)"
    aria-haspopup="dialog" :data-online="status.online" @click="dialog?.showModal()">
    <Smartphone aria-hidden="true" />
  </button>
  <dialog ref="dialog" class="settings-dialog phone-connection-dialog" aria-labelledby="phone-connection-title">
    <header>
      <h2 id="phone-connection-title"><Smartphone aria-hidden="true" /> {{ t('手机连接') }}</h2>
      <button class="quiet-icon" type="button" :aria-label="t('关闭')" autofocus @click="dialog?.close()"><X /></button>
    </header>
    <p class="phone-presence" :data-online="!!status?.online" role="status">{{ t(caption) }} <code>{{ status?.host }}</code></p>
    <p class="muted">{{ t('断开后，手机需要重新配对。桌面上正在运行的任务会继续。') }}</p>
    <div class="actions">
      <button class="action outline" type="button" :disabled="busy" @click="disconnect"><Unplug /> {{ t('断开并撤销配对') }}</button>
    </div>
  </dialog>
</template>

<style scoped>
.mobile-connection-toggle {
  display: grid; place-items: center; width: 33px; height: 33px; padding: 0; flex: none; position: relative;
}
.mobile-connection-toggle::after, .phone-presence::before {
  content: ""; width: 6px; height: 6px; flex: none; border-radius: 50%; background: var(--muted);
}
.mobile-connection-toggle::after { position: absolute; inset: auto 5px 5px auto; box-shadow: 0 0 0 2px var(--paper); }
.mobile-connection-toggle[data-online="true"]::after, .phone-presence[data-online="true"]::before { background: var(--green); }
.phone-connection-dialog { max-width: 360px; }
.phone-connection-dialog h2, .phone-presence { display: flex; align-items: center; gap: 7px; }
.phone-connection-dialog h2 svg { width: 17px; height: 17px; }
.phone-presence { flex-wrap: wrap; margin: 10px 0 5px; }
.phone-presence code { margin-inline-start: auto; color: var(--muted); font-size: 11px; }
.phone-connection-dialog .actions { margin-top: 14px; }
</style>
