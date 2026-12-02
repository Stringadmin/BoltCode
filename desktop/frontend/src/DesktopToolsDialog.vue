<script setup lang="ts">
import { t } from './i18n'
import { ref } from 'vue'
import { ChevronDown, Monitor, RefreshCw, X } from '@lucide/vue'
import { native, type BrowserPermission, type DesktopAccess, type DesktopWindow } from './native'

const dialog = ref<HTMLDialogElement>()
const access = ref<DesktopAccess>()
const browser = ref<BrowserPermission>('ask')
const target = ref('')
const windows = ref<DesktopWindow[]>([])
const busy = ref(false)
const error = ref('')
let chat = ''

async function action(task: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try { await task() } catch (cause) { error.value = cause instanceof Error ? cause.message : String(cause) }
  finally { busy.value = false }
}

async function show(id: string) {
  if (dialog.value?.open) return
  chat = id
  access.value = undefined
  windows.value = []
  dialog.value?.showModal()
  await action(async () => {
    const result = await native<DesktopAccess>('DesktopAccess', chat)
    access.value = result
    browser.value = result.browser
    target.value = result.window.id
    if (result.window.id) windows.value = [result.window]
  })
}

function loadWindows() {
  void action(async () => {
    windows.value = await native<DesktopWindow[]>('DesktopWindows')
    if (!windows.value.some(window => window.id === target.value)) target.value = ''
  })
}

function save() {
  void action(async () => {
    await native('SetDesktopAccess', chat, browser.value, target.value)
    dialog.value?.close()
  })
}

defineExpose({ show })
</script>

<template>
  <dialog ref="dialog" class="settings-dialog desktop-tools-dialog" aria-labelledby="desktop-tools-title" @cancel="busy && $event.preventDefault()">
    <form @submit.prevent="save">
      <header>
        <h2 id="desktop-tools-title"><Monitor /> {{ t('Agent 浏览器与桌面') }}</h2>
        <button class="quiet-icon" type="button" :aria-label="t('关闭桌面工具设置')" :disabled="busy" @click="dialog?.close()"><X /></button>
      </header>
      <p v-if="access && !access.available" class="muted">{{ t('桌面工具需要 Windows 和 .NET Framework 4.8。') }}</p>
      <p v-else-if="!chat" class="muted">{{ t('选择项目并建立对话后，可以授权 Agent 读取和操作。') }}</p>
      <fieldset v-else class="desktop-tool-options" :disabled="busy || !access?.available">
        <label>{{ t('Agent 浏览器') }}
          <span class="select-control settings-select">
            <select v-model="browser" class="menu-select">
              <option value="ask">{{ t('使用时询问') }}</option>
              <option value="allow">{{ t('允许本对话使用') }}</option>
              <option value="off">{{ t('禁止本对话使用') }}</option>
            </select><ChevronDown class="select-chevron" aria-hidden="true" />
          </span>
        </label>
        <label>{{ t('允许本对话访问的窗口') }}
          <span class="desktop-window-picker">
            <span class="select-control settings-select">
              <select v-model="target" class="menu-select">
                <option value="">{{ t('未授权') }}</option>
                <option v-for="window in windows" :key="window.id" :value="window.id">{{ window.title }}</option>
              </select><ChevronDown class="select-chevron" aria-hidden="true" />
            </span>
            <button class="quiet-icon" type="button" :title="t('读取窗口列表')" :aria-label="t('读取窗口列表')" @click="loadWindows"><RefreshCw /></button>
          </span>
        </label>
        <p class="muted">{{ t('读取的内容会发给当前模型。访问新站点、点击或填写时会请求确认。') }}</p>
      </fieldset>
      <p v-if="error" class="failure" role="alert">{{ t(error) }}</p>
      <div class="actions" v-if="chat && access?.available">
        <button class="action outline" type="button" :disabled="busy" @click="dialog?.close()">{{ t('取消') }}</button>
        <button class="action primary" type="submit" :disabled="busy">{{ t('保存授权') }}</button>
      </div>
    </form>
  </dialog>
</template>
