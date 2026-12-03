<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { Check, Copy, Link2, Unplug } from '@lucide/vue'
import { t } from './i18n'
import { copyText, mobileNative, subscribeMobileLink, type MobileLink } from './native'

defineProps<{ hasProject: boolean }>()
const addresses = ref<string[]>([])
const host = ref('')
const link = ref<MobileLink>()
const busy = ref(false)
const copied = ref(false)
const error = ref('')
let unbind: (() => void) | undefined
let disposed = false

async function refreshLink() {
  try {
    link.value = await mobileNative<MobileLink>('Link')
  } catch (cause) {
    error.value = String(cause)
  }
}

async function refresh() {
  addresses.value = await mobileNative<string[]>('Addresses')
  if (!addresses.value.includes(host.value)) host.value = addresses.value[0] || ''
  await refreshLink()
}

async function change(open: boolean) {
  busy.value = true
  error.value = ''
  copied.value = false
  try {
    if (open) link.value = await mobileNative<MobileLink>('Start', host.value)
    else {
      await mobileNative('Stop')
      await refresh()
    }
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    busy.value = false
  }
}

async function copyCode() {
  try {
    if (link.value?.code) await copyText(link.value.code)
    copied.value = true
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : String(cause)
  }
}

onMounted(async () => {
  const unsubscribe = await subscribeMobileLink(refreshLink).catch(() => undefined)
  if (disposed) unsubscribe?.()
  else {
    unbind = unsubscribe
    void refresh().catch(cause => { error.value = String(cause) })
  }
})
onBeforeUnmount(() => {
  disposed = true
  unbind?.()
})
</script>

<template>
  <section class="settings-page mobile-settings">
    <div class="settings-page-heading"><h2>{{ t('手机连接') }}</h2></div>
    <p class="muted">{{ t('让 Android 手机和电脑连到同一个局域网。') }}</p>
    <template v-if="link?.code">
      <div class="mobile-pair">
        <img :src="link.qr" :alt="t('手机配对二维码')" width="184" height="184">
        <div>
          <strong>{{ t('用 BoltCode 手机版扫码') }}</strong>
          <code>{{ link.host }}</code>
          <p class="muted">{{ t('配对后，手机可以查看当前项目并操作对话。') }}</p>
          <button class="action outline" type="button" @click="copyCode"><Check v-if="copied" /><Copy v-else /> {{ t(copied ? '已复制' : '复制配对码') }}</button>
        </div>
      </div>
      <button class="action outline" type="button" :disabled="busy" @click="change(false)"><Unplug /> {{ t('断开并撤销配对') }}</button>
    </template>
    <template v-else>
      <label v-if="addresses.length">{{ t('局域网地址') }}
        <select v-model="host"><option v-for="address in addresses" :key="address" :value="address">{{ address }}</option></select>
      </label>
      <p v-else class="muted">{{ t('未检测到可用的局域网 IPv4 地址。') }}</p>
      <p v-if="!hasProject" class="muted">{{ t('请先打开要连接的项目') }}</p>
      <button class="action outline" type="button" :disabled="busy || !hasProject || !host" @click="change(true)"><Link2 /> {{ t('开启手机连接') }}</button>
    </template>
    <p v-if="error" class="failure" role="alert">{{ t(error) }}</p>
  </section>
</template>

<style scoped>
.mobile-settings label { display: flex; gap: 10px; align-items: center; }
.mobile-settings select { color: var(--ink); background: var(--paper); border: 1px solid var(--line); border-radius: 6px; padding: 4px 8px; }
.mobile-pair { display: flex; flex-wrap: wrap; align-items: center; gap: 16px; }
.mobile-pair > div { display: grid; gap: 8px; max-width: 230px; }
.mobile-pair img { border-radius: 10px; background: white; }
.mobile-settings button { justify-self: start; }
</style>
