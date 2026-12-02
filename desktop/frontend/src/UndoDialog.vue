<script setup lang="ts">
import { t } from './i18n'
import { nextTick, ref } from 'vue'
import { FileCode2, LoaderCircle, RotateCcw, X } from '@lucide/vue'
import { native, type FolderChangeDetail, type UndoPreview } from './native'

const emit = defineEmits<{ restored: [] }>()
const dialog = ref<HTMLDialogElement>()
const preview = ref<UndoPreview>()
const loading = ref(false)
const applying = ref(false)
const error = ref('')
const selected = ref<string[]>([])
const detail = ref<FolderChangeDetail>()
const detailPath = ref('')
let detailRequest = 0
let request = 0
let target: { chat: string; turn: string } | undefined

async function load() {
  if (!target) return
  const generation = ++request
  preview.value = undefined
  detail.value = undefined
  detailPath.value = ''
  detailRequest++
  error.value = ''
  loading.value = true
  try {
    try {
      const overview = await native<UndoPreview>('UndoFileList', target.chat, target.turn)
      if (generation !== request) return
      if (overview.files?.length) preview.value = overview
    } catch { /* The live preview supplies the final error. */ }
    if (generation !== request || !target) return
    const result = await native<UndoPreview>('PreviewUndo', target.chat, target.turn)
    if (generation === request) {
      preview.value = result
      selected.value = result.files.filter(file => !file.block && !file.restored).map(file => file.path)
    }
  } catch (cause) {
    if (generation === request) error.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    if (generation === request) loading.value = false
  }
}

async function show(chat: string, turn: string) {
  if (!dialog.value || dialog.value.open) return
  const selection = { chat, turn }
  target = selection
  void load()
  await nextTick()
  if (target === selection && !dialog.value?.open) dialog.value?.showModal()
}

function reset() {
  if (dialog.value?.open) return
  request++
  detailRequest++
  target = undefined
}

async function viewFile(path: string) {
  if (!target) return
  const version = ++detailRequest
  detailPath.value = detailPath.value === path ? '' : path
  detail.value = undefined
  if (!detailPath.value) return
  try {
    const next = await native<FolderChangeDetail>('FolderDiff', target.chat, target.turn, path)
    if (version === detailRequest) detail.value = next
  } catch (cause) {
    if (version === detailRequest) error.value = cause instanceof Error ? cause.message : String(cause)
  }
}

async function apply() {
  if (!target || !preview.value?.allowed || applying.value) return
  applying.value = true
  try {
    if (preview.value.partial) await native('UndoFolderFiles', target.chat, target.turn, selected.value)
    else await native('UndoTurn', target.chat, target.turn)
    dialog.value?.close()
    emit('restored')
  } catch (cause) {
    preview.value = undefined
    error.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    applying.value = false
  }
}

defineExpose({ show })
</script>

<template>
  <dialog ref="dialog" class="settings-dialog undo-dialog" :class="{ 'folder-undo': preview?.partial }" aria-labelledby="undo-title" @close="reset" @cancel="applying && $event.preventDefault()"
    @keydown.ctrl.n.stop @keydown.ctrl.o.stop>
    <form @submit.prevent="apply">
      <header><h2 id="undo-title"><RotateCcw /> {{ preview?.partial ? t('文件夹改动预览') : t('撤回本轮改动') }}</h2>
        <button type="button" class="quiet-icon" :aria-label="t('关闭撤回预览')" :disabled="applying" @click="dialog?.close()"><X /></button>
      </header>
      <p v-if="error" class="failure" role="alert">{{ t(error) }}</p>
      <p v-else-if="loading" class="muted busy-label" role="status"><LoaderCircle class="spinning" /> {{ t('正在比对当前工作区…') }}</p>
      <template v-if="preview && !error">
        <p v-if="loading" class="sr-only">{{ t('以下是本轮记录的改动文件。') }}</p>
        <p v-else-if="preview.alreadyRestored" class="muted">{{ t('这些文件已经恢复，可以确认撤回记录。') }}</p>
        <p v-else-if="preview.partial" class="muted">{{ t('点击文件查看改前、改后内容，勾选要恢复的文件。') }}</p>
        <p v-else class="muted">{{ t('会恢复下列工作区文件。对话记录和 Git 提交会保留。') }}</p>
        <ul class="undo-files" :class="{ 'folder-undo-files': preview.partial }">
          <li v-for="file in preview.files" :key="file.path">
            <input v-if="preview.partial" v-model="selected" :value="file.path" type="checkbox" :aria-label="t('恢复 ') + file.path"
              :disabled="loading || applying || !!file.block || file.restored">
            <FileCode2 v-else />
            <button v-if="preview.partial" class="folder-undo-path" type="button" :disabled="loading" :aria-expanded="detailPath === file.path" @click="viewFile(file.path)">{{ file.path }}</button>
            <span v-else :title="file.path">{{ file.path }}</span>
            <span :class="{ failure: file.block }">{{ file.block || (file.restored || preview.alreadyRestored ? t('已恢复') : file.action) }}</span>
          </li>
        </ul>
        <div v-if="detail" class="folder-diff">
          <p v-if="detail.binary" class="muted">{{ t('二进制文件可恢复字节内容。') }}</p>
          <template v-else>
            <div><strong>{{ t('改前') }}</strong><pre>{{ detail.beforeExists ? detail.before : t('文件不存在') }}</pre></div>
            <div><strong>{{ t('改后') }}</strong><pre>{{ detail.afterExists ? detail.after : t('文件不存在') }}</pre></div>
            <small v-if="detail.truncated" class="muted">{{ t('预览仅显示文件开头，恢复使用完整快照。') }}</small>
          </template>
        </div>
      </template>
      <footer class="settings-actions">
        <button v-if="!loading && (!preview?.allowed || error)" type="button" class="action outline" :disabled="applying" @click="load">{{ t('刷新预览') }}</button>
        <div class="actions">
          <button class="action outline" type="button" autofocus :disabled="applying" @click="dialog?.close()">{{ t('取消') }}</button>
          <button class="action primary" :disabled="loading || !preview?.allowed || applying || (preview.partial && !preview.alreadyRestored && !selected.length)">
            {{ applying ? t('正在撤回…') : preview?.alreadyRestored ? t('确认已恢复') : preview?.partial ? t('恢复所选文件') : t('确认撤回') }}</button>
        </div>
      </footer>
    </form>
  </dialog>
</template>
