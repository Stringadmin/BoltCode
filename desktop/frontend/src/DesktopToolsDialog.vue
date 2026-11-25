<script setup lang="ts">
import { ref } from 'vue'
import { Globe, Monitor, RefreshCw, X } from '@lucide/vue'
import { native, type DesktopAccess, type DesktopWindow } from './native'

const dialog = ref<HTMLDialogElement>()
const access = ref<DesktopAccess>()
const browser = ref(false)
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

function openBrowser() { void action(async () => { await native('OpenBuiltInBrowser') }) }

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
        <h2 id="desktop-tools-title"><Monitor /> 浏览器与桌面</h2>
        <button class="quiet-icon" type="button" aria-label="关闭桌面工具设置" :disabled="busy" @click="dialog?.close()"><X /></button>
      </header>
      <button class="action outline" type="button" :disabled="busy || !access?.available" @click="openBrowser"><Globe /> 打开 Agent 浏览器</button>
      <p v-if="access && !access.available" class="muted">桌面工具需要 Windows 和 .NET Framework 4.8。</p>
      <p v-else-if="!chat" class="muted">选择项目并建立对话后，可以授权 Agent 读取和操作。</p>
      <fieldset v-else class="desktop-tool-options" :disabled="busy || !access?.available">
        <label class="desktop-tool-check"><input v-model="browser" type="checkbox"> 允许本对话读取 Agent 浏览器</label>
        <label>允许本对话访问的窗口
          <span class="desktop-window-picker">
            <select v-model="target">
              <option value="">未授权</option>
              <option v-for="window in windows" :key="window.id" :value="window.id">{{ window.title }}</option>
            </select>
            <button class="quiet-icon" type="button" title="读取窗口列表" aria-label="读取窗口列表" @click="loadWindows"><RefreshCw /></button>
          </span>
        </label>
        <p class="muted">读取的内容会发给当前模型。打开网页、点击和填写需要逐次确认。</p>
      </fieldset>
      <p v-if="error" class="failure" role="alert">{{ error }}</p>
      <div class="actions" v-if="chat && access?.available">
        <button class="action outline" type="button" :disabled="busy" @click="dialog?.close()">取消</button>
        <button class="action primary" type="submit" :disabled="busy">保存授权</button>
      </div>
    </form>
  </dialog>
</template>
