<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { Archive, ArrowUpRight, LoaderCircle, Search, X } from '@lucide/vue'
import { t } from './i18n'
import { native, type ChatSearchHit, type ChatSearchResult } from './native'

const props = defineProps<{ project: string; name: string }>()
const emit = defineEmits<{ select: [hit: ChatSearchHit] }>()
const dialog = ref<HTMLDialogElement>()
const input = ref<HTMLInputElement>()
const query = ref('')
const includeArchived = ref(true)
const hits = ref<ChatSearchHit[]>([])
const limited = ref(false)
const active = ref(-1)
const loading = ref(false)
const error = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let revision = 0

function cancel() {
  clearTimeout(timer)
  revision++
}

function search() {
  cancel()
  hits.value = []
  limited.value = false
  active.value = -1
  error.value = ''
  const text = query.value.trim()
  loading.value = !!text && !!dialog.value?.open && !!props.project
  if (!loading.value) return
  const key = revision
  timer = setTimeout(async () => {
    try {
      const result = await native<ChatSearchResult>('SearchChats', text, includeArchived.value)
      if (key !== revision) return
      hits.value = result.hits
      limited.value = result.limited
      active.value = result.hits.length ? 0 : -1
    } catch (cause) {
      if (key === revision) error.value = cause instanceof Error ? cause.message : String(cause)
    } finally {
      if (key === revision) loading.value = false
    }
  }, 140)
}

function open() {
  if (!props.project || !dialog.value || dialog.value.open) return
  dialog.value.showModal()
  input.value?.select()
  search()
}

function choose(hit: ChatSearchHit) {
  cancel()
  dialog.value?.close()
  emit('select', hit)
}

function dismiss(event: KeyboardEvent) {
  if (event.isComposing) return
  event.preventDefault()
  event.stopPropagation()
  dialog.value?.close()
}

function keydown(event: KeyboardEvent) {
  if (event.isComposing || !hits.value.length || dialog.value?.open !== true) return
  if (event.key === 'Enter') {
    const hit = hits.value[active.value]
    if (!hit) return
    event.preventDefault()
    choose(hit)
    return
  }
  if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return
  event.preventDefault()
  const offset = event.key === 'ArrowDown' ? 1 : -1
  active.value = (active.value + offset + hits.value.length) % hits.value.length
  void nextTick(() => document.getElementById('chat-search-hit-' + active.value)?.scrollIntoView({ block: 'nearest' }))
}

watch([query, includeArchived], search, { flush: 'sync' })
watch(() => props.project, () => {
  query.value = ''
  cancel()
  dialog.value?.close()
}, { flush: 'sync' })
onBeforeUnmount(cancel)
defineExpose({ open })
</script>

<template>
  <dialog ref="dialog" class="settings-dialog chat-search" aria-labelledby="chat-search-title" @close="!dialog?.open && cancel()"
    @keydown.esc="dismiss" @keydown.ctrl.k.stop.prevent @keydown.ctrl.n.stop.prevent @keydown.ctrl.o.stop.prevent>
    <header>
      <h2 id="chat-search-title">{{ t('搜索对话') }} <span v-if="name" class="muted">{{ name }}</span></h2>
      <button class="quiet-icon" type="button" :aria-label="t('关闭')" @click="dialog?.close()"><X /></button>
    </header>
    <div class="chat-search-input">
      <Search aria-hidden="true" />
      <input ref="input" v-model="query" type="search" autofocus autocomplete="off" spellcheck="false" maxlength="120"
        role="combobox" aria-autocomplete="list" aria-controls="chat-search-results"
        :aria-label="t('输入标题或消息关键词')" :placeholder="t('输入标题或消息关键词')"
        :aria-expanded="hits.length > 0" :aria-activedescendant="active >= 0 ? 'chat-search-hit-' + active : undefined" @keydown="keydown">
    </div>
    <label class="chat-search-filter"><input v-model="includeArchived" type="checkbox"> {{ t('包含已归档对话') }}</label>
    <div id="chat-search-results" role="listbox" :aria-label="t('匹配的对话和消息')" :aria-busy="loading">
      <div v-for="(hit, i) in hits" :id="'chat-search-hit-' + i" :key="hit.chatId + ':' + hit.turn + ':' + hit.kind"
        class="chat-search-result" role="option" :aria-selected="i === active" @mousedown.prevent @click="choose(hit)">
        <div class="search-result-heading">
          <Archive v-if="hit.archived" aria-hidden="true" class="muted" />
          <strong v-if="hit.kind === 'title'">{{ hit.before }}<mark>{{ hit.match }}</mark>{{ hit.after }}</strong>
          <strong v-else>{{ hit.title === '新对话' ? t(hit.title) : hit.title }}</strong>
          <span v-if="hit.kind !== 'title'" class="muted">{{ t(hit.kind === 'user' ? '用户消息' : 'Agent 回复') }}</span>
          <ArrowUpRight aria-hidden="true" />
        </div>
        <p v-if="hit.kind !== 'title'">{{ hit.before }}<mark>{{ hit.match }}</mark>{{ hit.after }}</p>
      </div>
    </div>
    <p v-if="query.trim()" class="chat-search-status" :class="{ failure: !!error }" role="status">
      <LoaderCircle v-if="loading" class="spinning" aria-hidden="true" />
      {{ error || (loading ? t('正在查找…') : limited ? t('显示前 {0} 条结果', hits.length) : hits.length ? t('{0} 条结果', hits.length) : t('没有找到匹配的对话或消息')) }}
    </p>
  </dialog>
</template>

<style scoped>
.chat-search { width: min(calc(100% - 24px), 620px); max-height: min(620px, calc(100dvh - 36px)); }
.chat-search[open] { display: grid; grid-template-rows: auto auto auto minmax(0,1fr) auto; gap: 9px; }
.chat-search header, .search-result-heading { display: flex; align-items: center; gap: 6px; }
.chat-search header { justify-content: space-between; }
.chat-search h2 { display: flex; align-items: baseline; gap: 8px; min-width: 0; }
.chat-search h2 span { font-size: 12px; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.chat-search-input { position: relative; }
.chat-search-input svg { position: absolute; width: 16px; height: 16px; inset: 50% auto auto 11px; translate: 0 -50%; color: var(--muted); pointer-events: none; }
.chat-search-input input { margin: 0; min-height: 41px; padding-inline-start: 36px; }
.chat-search .chat-search-filter { display: flex; align-items: center; gap: 5px; width: fit-content; font-size: 12px; color: var(--muted); }
.chat-search-filter input { margin: 0; width: auto; min-height: 0; accent-color: var(--active); }
#chat-search-results { overflow: auto; overscroll-behavior: contain; scrollbar-width: thin; }
.chat-search-result { border: 1px solid transparent; border-radius: 7px; padding: 7px 8px; cursor: pointer; }
.chat-search-result:hover { background: var(--hover); }
.chat-search-result[aria-selected="true"] { border-color: var(--line-strong); background: var(--tint); }
.search-result-heading strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; margin-inline-end: auto; }
.search-result-heading svg, .chat-search-status svg { width: 14px; height: 14px; flex: none; }
.search-result-heading > span { flex: none; font-size: 11px; }
.chat-search-result p { font-size: 12px; overflow-wrap: anywhere; color: var(--muted); line-height: 1.5; }
.chat-search-result mark { color: var(--ink); background: color-mix(in srgb, var(--active) 24%, var(--paper)); border-radius: 2px; }
.chat-search-status { display: flex; align-items: center; gap: 5px; font-size: 12px; color: var(--muted); }
.chat-search-status.failure { color: var(--rose); }
</style>
