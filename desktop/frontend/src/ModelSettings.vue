<script setup lang="ts">
import { t } from './i18n'
import { computed, ref, watch } from 'vue'
import { Cable, Check, ChevronDown, Cpu, PencilLine, Plus, Radio } from '@lucide/vue'
import { modelProblem } from './modelProblems'
import { native, type Model, type ModelChannel, type ModelProbe, type Provider, type ReasoningEffort } from './native'

const props = defineProps<{ active: Model; models: Model[]; channels: ModelChannel[]; providers: Provider[]; guided: boolean }>()
const emit = defineEmits<{ saved: []; ready: [] }>()
const selectedID = ref('')
const channel = computed(() => props.channels.find(item => item.id === selectedID.value))
const models = computed(() => props.models.filter(item => item.channelId === selectedID.value))
const channelEditor = ref(false)
const modelEditor = ref(false)
const creatingChannel = ref(false)
const editingID = ref('')
const channelLabel = ref('')
const provider = ref('openai')
const url = ref('')
const key = ref('')
const label = ref('')
const modelID = ref('')
const modelInput = ref<HTMLInputElement>()
const contextWindow = ref('')
const effort = ref<ReasoningEffort>('auto')
const busy = ref('')
const error = ref('')
const probe = ref<ModelProbe>()
const problem = computed(() => modelProblem(probe.value?.kind))
const catalog = computed(() => props.providers.some(item => item.id === provider.value) ? props.providers :
  [...props.providers, { id: provider.value, label: provider.value, baseURL: '', custom: true }])
const providerInfo = computed(() => catalog.value.find(item => item.id === provider.value))
const address = computed(() => (url.value.trim() || providerInfo.value?.baseURL || '').replace(/\/+$/, ''))
const storedKey = computed(() => !creatingChannel.value && channel.value?.hasKey && channel.value.provider === provider.value &&
  channel.value.baseURL.replace(/\/+$/, '') === address.value)
const localEndpoint = computed(() => {
  try {
    const host = new URL(address.value).hostname
    return host === 'localhost' || host === '[::1]' || /^127\.(?:\d+\.){2}\d+$/.test(host)
  } catch { return false }
})
const effortNames: Record<ReasoningEffort, string> = { auto: '默认', low: '低', medium: '中', high: '高', xhigh: '超高' }

watch(() => props.channels, (channels) => {
  if (!channels.some(item => item.id === selectedID.value)) {
    selectedID.value = props.active.channelId || channels[0]?.id || ''
  }
  if (!channels.length && !channelEditor.value) editChannel(true)
}, { immediate: true })

function clearFeedback() {
  error.value = ''
  probe.value = undefined
}
watch(modelID, () => { probe.value = undefined })
watch(modelInput, input => { if (props.guided) input?.focus() }, { flush: 'post' })

function selectChannel(id: string) {
  selectedID.value = id
  channelEditor.value = false
  modelEditor.value = false
  key.value = ''
  clearFeedback()
}

function editChannel(create: boolean) {
  creatingChannel.value = create
  channelLabel.value = create ? '' : channel.value?.label || ''
  provider.value = create ? 'openai' : channel.value?.provider || 'openai'
  url.value = create ? '' : channel.value?.baseURL || ''
  key.value = ''
  channelEditor.value = true
  modelEditor.value = false
  clearFeedback()
}

function changeProvider() {
  url.value = provider.value === channel.value?.provider && !creatingChannel.value ? channel.value.baseURL : ''
  key.value = ''
  clearFeedback()
}

function editModel(model?: Model) {
  editingID.value = model?.id || ''
  label.value = model?.label || ''
  modelID.value = model?.name || ''
  contextWindow.value = model?.contextWindow ? String(model.contextWindow) : ''
  effort.value = model?.reasoningEffort || 'auto'
  modelEditor.value = true
  channelEditor.value = false
  clearFeedback()
}

async function saveChannel() {
  if (busy.value) return
  busy.value = 'channel'
  clearFeedback()
  try {
    const added = creatingChannel.value
    const saved = await native<ModelChannel>('SaveModelChannel', creatingChannel.value ? '' : selectedID.value,
      channelLabel.value, provider.value, url.value, key.value)
    selectChannel(saved.id)
    if (added) editModel()
    emit('saved')
  } catch (cause) {
    error.value = String(cause instanceof Error ? cause.message : cause)
  } finally { busy.value = '' }
}

async function saveModel() {
  if (busy.value || !channel.value) return
  busy.value = 'model'
  clearFeedback()
  try {
    const saved = await native<Model>('SaveChannelModelWithContext', selectedID.value, editingID.value, label.value,
      modelID.value, effort.value, contextWindow.value)
    if (props.guided && props.active.id && props.active.id !== saved.id && saved.ready) {
      await native('SelectModel', saved.id)
    }
    modelEditor.value = false
    if (props.guided && saved.ready) emit('ready')
    else emit('saved')
  } catch (cause) {
    error.value = String(cause instanceof Error ? cause.message : cause)
  } finally { busy.value = '' }
}

async function testModel() {
  if (busy.value || !channel.value || !modelID.value.trim()) return
  busy.value = 'test'
  clearFeedback()
  try {
    probe.value = await native<ModelProbe>('ProbeChannelModel', selectedID.value, modelID.value)
  } catch (cause) {
    error.value = String(cause instanceof Error ? cause.message : cause)
  } finally { busy.value = '' }
}

async function activate(id: string) {
  if (busy.value) return
  busy.value = 'select'
  clearFeedback()
  try {
    await native('SelectModel', id)
    emit('saved')
  } catch (cause) {
    error.value = String(cause instanceof Error ? cause.message : cause)
  } finally { busy.value = '' }
}
</script>

<template>
  <section class="settings-page channel-settings">
    <div class="settings-page-heading">
      <h2>{{ t('模型与渠道') }}</h2>
      <button class="action outline" type="button" :disabled="!!busy || (creatingChannel && channelEditor)" @click="editChannel(true)"><Plus /> {{ t('新增渠道') }}</button>
    </div>
    <div v-if="channels.length" class="settings-section channel-switch">
      <label>{{ t('渠道') }}
        <span class="select-control settings-select">
          <select class="menu-select" :aria-label="t('渠道')" :value="selectedID" :disabled="!!busy" @change="selectChannel(($event.target as HTMLSelectElement).value)">
            <option v-for="item in channels" :key="item.id" :value="item.id">{{ item.label }}</option>
          </select>
          <ChevronDown class="select-chevron" aria-hidden="true" />
        </span>
      </label>
      <button v-if="channel" class="action outline" type="button" :disabled="!!busy" @click="editChannel(false)"><PencilLine /> {{ t('编辑渠道') }}</button>
    </div>
    <form v-if="channelEditor" class="settings-section settings-editor" @submit.prevent="saveChannel">
      <h3>{{ creatingChannel ? t('新增渠道') : t('编辑渠道') }}</h3>
      <fieldset :disabled="!!busy" class="settings-fields">
        <label>{{ t('渠道名称') }}<input v-model.trim="channelLabel" required maxlength="64" :placeholder="t('例如 RightCode')" autocomplete="off"></label>
        <label>{{ t('供应商与协议') }}
          <span class="select-control settings-select"><select v-model="provider" class="menu-select" @change="changeProvider">
            <option v-for="item in catalog" :key="item.id" :value="item.id">{{ item.label }}</option>
          </select><ChevronDown class="select-chevron" aria-hidden="true" /></span>
        </label>
        <label class="settings-field-wide">{{ t('API 地址') }}
          <input v-model.trim="url" type="url" :required="!providerInfo?.baseURL" :placeholder="providerInfo?.baseURL || 'https://'" spellcheck="false" autocomplete="off">
        </label>
        <label class="settings-field-wide">API Key
          <input v-model.trim="key" type="password" autocomplete="off" :required="!storedKey && !localEndpoint"
            :placeholder="storedKey ? t('留空沿用已保存密钥') : localEndpoint ? t('本机服务可留空') : ''">
        </label>
      </fieldset>
      <div class="actions">
        <button v-if="channels.length" class="action outline" type="button" :disabled="!!busy" @click="selectChannel(selectedID)">{{ t('取消') }}</button>
        <button class="action primary" type="submit" :disabled="!!busy">{{ busy === 'channel' ? t('正在保存…') : t('保存渠道') }}</button>
      </div>
    </form>
    <template v-else-if="channel">
      <p class="settings-path"><Cable /> <span>{{ channel.baseURL }}</span></p>
      <section class="settings-section">
        <div class="settings-subheading"><h3>{{ t('渠道模型') }}</h3>
          <button class="action outline" type="button" :disabled="!!busy" @click="editModel()"><Plus /> {{ t('添加模型') }}</button>
        </div>
        <ul v-if="models.length" class="settings-list">
          <li v-for="model in models" :key="model.id">
            <Cpu />
            <div>
              <strong>{{ model.label }}</strong>
              <small>{{ model.name }}<template v-if="model.contextWindow"> · {{ model.contextWindow.toLocaleString() }} tokens</template></small>
            </div>
            <span v-if="model.id === active.id" class="settings-current"><Check /> {{ t('当前') }}</span>
            <button v-else class="action outline" type="button" :disabled="!!busy || !model.ready" @click="activate(model.id)">{{ t('使用') }}</button>
            <button class="quiet-icon" type="button" :aria-label="t('编辑模型 ') + model.label" :title="t('编辑模型')" :disabled="!!busy" @click="editModel(model)"><PencilLine /></button>
          </li>
        </ul>
        <p v-else-if="!modelEditor" class="muted">{{ t('此渠道还没有模型。') }}</p>
      </section>
      <form v-if="modelEditor" class="settings-section settings-editor" @submit.prevent="saveModel">
        <h3>{{ editingID ? t('编辑模型') : t('添加模型') }}</h3>
        <fieldset :disabled="!!busy" class="settings-fields">
          <label class="settings-field-wide">{{ t('模型 ID') }}<input ref="modelInput" v-model.trim="modelID" required spellcheck="false" autocomplete="off"></label>
          <label>{{ t('显示名称') }}<input v-model.trim="label" maxlength="64" :placeholder="modelID || t('可选')" autocomplete="off"></label>
          <label>{{ t('思维强度') }}
            <span class="select-control settings-select"><select v-model="effort" class="menu-select">
              <option v-for="(name, id) in effortNames" :key="id" :value="id">{{ t(name) }}</option>
            </select><ChevronDown class="select-chevron" aria-hidden="true" /></span>
          </label>
          <label>{{ t('上下文大小（tokens）') }}
            <input v-model.trim="contextWindow" maxlength="32" :placeholder="t('留空自动 · 例如 128k')" spellcheck="false" autocomplete="off">
          </label>
        </fieldset>
        <div v-if="probe?.kind" class="model-probe" role="alert">
          <strong class="failure">{{ problem?.title || t('模型连接失败') }}</strong>
          <p v-if="problem?.hint" class="muted">{{ problem.hint }}</p>
          <details v-if="probe.detail"><summary>{{ t('查看错误详情') }}</summary><pre>{{ probe.detail }}</pre></details>
        </div>
        <p v-else-if="probe" class="success" role="status">{{ t('连接成功 · {0} ms', probe.latencyMs) }}</p>
        <div class="settings-actions">
          <button class="action outline" type="button" :disabled="!!busy || !modelID" @click="testModel"><Radio /> {{ busy === 'test' ? t('测试中…') : t('测试连接') }}</button>
          <div class="actions">
            <button class="action outline" type="button" :disabled="!!busy" @click="modelEditor = false; clearFeedback()">{{ t('取消') }}</button>
            <button class="action primary" type="submit" :disabled="!!busy">{{ busy === 'model' ? t('正在保存…') : guided ? t('保存并使用') : t('保存模型') }}</button>
          </div>
        </div>
      </form>
    </template>
    <p v-if="error" class="failure" role="alert">{{ t(error) }}</p>
  </section>
</template>
