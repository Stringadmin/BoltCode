<script setup lang="ts">
import { locale, setLocale, t } from './i18n'
import { computed, nextTick, ref } from 'vue'
import { Cable, FolderOpen, Languages, Palette, RefreshCw, Settings2, Smartphone, X } from '@lucide/vue'
import AppearanceSettings from './AppearanceSettings.vue'
import ModelSettings from './ModelSettings.vue'
import MobileSettings from './MobileSettings.vue'
import ProjectSettings from './ProjectSettings.vue'
import UpdateSettings from './UpdateSettings.vue'
import type { Appearance } from './appearance'
import { afterDialogExit } from './motion'
import type { State, UpdateState } from './native'

const props = defineProps<{ state: State; rules: string[]; appearance: Appearance; update?: UpdateState; updateBlocked: boolean }>()
const emit = defineEmits<{ saved: []; modelReady: []; access: []; archive: [path: string]; appearance: [value: Appearance] }>()
const tabs = [
  { id: 'models', label: '模型与渠道', icon: Cable },
  { id: 'project', label: '项目', icon: FolderOpen },
  { id: 'appearance', label: '外观', icon: Palette },
  { id: 'language', label: '语言', icon: Languages },
  { id: 'mobile', label: '手机连接', icon: Smartphone },
  { id: 'updates', label: '版本与更新', icon: RefreshCw },
] as const
type Tab = typeof tabs[number]['id']
const active = ref<Tab>('models')
const version = computed(() => props.update?.current || import.meta.env.VITE_BOLTCODE_VERSION || '开发版')
const dialog = ref<HTMLDialogElement>()
const visible = ref(false)
const guided = ref(false)
const body = ref<HTMLElement>()

function switchTab(tab: Tab) {
  active.value = tab
  if (body.value) body.value.scrollTop = 0
}

async function open(tab?: Tab, firstModel = false) {
  if (tab) switchTab(tab)
  guided.value = firstModel
  if (dialog.value?.open) return
  visible.value = true
  await nextTick()
  if (dialog.value && !dialog.value.open) dialog.value.showModal()
}

function finishModelSetup() {
  dialog.value?.close()
  emit('modelReady')
}

defineExpose({ open })
</script>

<template>
  <dialog ref="dialog" class="settings-dialog settings-hub" aria-labelledby="settings-title"
    @close="afterDialogExit($event, () => { visible = false })"
    @keydown.ctrl.n.stop @keydown.ctrl.o.stop>
    <div v-if="visible" class="settings-layout">
      <header class="settings-top">
        <h1 id="settings-title"><Settings2 /> {{ t('设置') }} <small class="muted">{{ t(version) }}</small></h1>
        <button class="quiet-icon" type="button" :aria-label="t('关闭设置')" :title="t('关闭设置')" autofocus @click="dialog?.close()"><X /></button>
      </header>
      <nav class="settings-nav" :aria-label="t('设置分类')">
        <button v-for="tab in tabs" :key="tab.id" type="button" :aria-current="active === tab.id ? 'page' : undefined"
          @click="switchTab(tab.id)"><component :is="tab.icon" /> <span>{{ t(tab.label) }}</span></button>
      </nav>
      <div ref="body" class="settings-body">
        <ModelSettings v-if="active === 'models'" :active="state.model" :models="state.models" :channels="state.modelChannels" :providers="state.providers"
          :guided="guided" @saved="emit('saved')" @ready="finishModelSetup" />
        <ProjectSettings v-else-if="active === 'project'" :state="state" :rules="rules" @saved="emit('saved')" @access="emit('access')" @archive="emit('archive', $event)" />
        <AppearanceSettings v-else-if="active === 'appearance'" :appearance="appearance" @change="emit('appearance', $event)" />
        <MobileSettings v-else-if="active === 'mobile'" :has-project="!!state.repository" />
        <UpdateSettings v-else-if="active === 'updates'" :update="update" :blocked="updateBlocked" />
        <section v-else class="settings-page">
          <div class="settings-page-heading"><h2>{{ t('界面语言') }}</h2></div>
          <div class="settings-segmented" role="group" :aria-label="t('界面语言')">
            <button type="button" lang="zh-CN" :aria-pressed="locale === 'zh-CN'" @click="setLocale('zh-CN')">简体中文</button>
            <button type="button" lang="en" :aria-pressed="locale === 'en'" @click="setLocale('en')">English</button>
          </div>
        </section>
      </div>
    </div>
  </dialog>
</template>
