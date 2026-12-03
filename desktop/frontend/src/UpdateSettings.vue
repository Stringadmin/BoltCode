<script setup lang="ts">
import { computed, ref } from 'vue'
import { CircleCheck, Download, ExternalLink, RefreshCw, RotateCw } from '@lucide/vue'
import { formatDate, t } from './i18n'
import { desktopRuntime, updateNative, type UpdatePreferences, type UpdateState } from './native'

const props = defineProps<{ update?: UpdateState; blocked: boolean }>()
const saving = ref(false)
const localError = ref('')
const stage = computed(() => props.update?.stage || 'idle')
const busy = computed(() => ['checking', 'downloading', 'installing'].includes(stage.value))
const status = computed(() => ({
  idle: '尚未检查更新', checking: '正在检查 GitHub 版本…', current: '没有可用的新版本',
  available: '发现新版本', downloading: '正在下载更新…', ready: '更新已下载并通过校验',
  installing: '正在准备重启…', error: '检查更新失败',
})[stage.value])
const route = computed(() => props.update?.route === 'china' ? '国内加速 · GHFast' : props.update?.route === 'cache' ? '本机已下载' : 'GitHub 直连')
const progress = computed(() => props.update?.total ? Math.min(100, Math.round(100 * (props.update.written || 0) / props.update.total)) : undefined)

async function run(method: 'Check' | 'Download' | 'Install') {
  localError.value = ''
  try {
    await updateNative(method)
  } catch (cause) {
    localError.value = cause instanceof Error ? cause.message : String(cause)
  }
}

async function preference(change: Partial<UpdatePreferences>) {
  if (!props.update || saving.value) return
  saving.value = true
  localError.value = ''
  try {
    await updateNative('SetPreferences', { ...props.update.preferences, ...change })
  } catch (cause) {
    localError.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    saving.value = false
  }
}

async function openNotes() {
  if (!props.update?.releaseUrl) return
  try {
    const { Browser } = await desktopRuntime()
    await Browser.OpenURL(props.update.releaseUrl)
  } catch (cause) {
    localError.value = cause instanceof Error ? cause.message : String(cause)
  }
}
</script>

<template>
  <section class="settings-page update-settings">
    <div class="settings-page-heading"><h2>{{ t('版本与更新') }}</h2></div>
    <section class="update-card">
      <div class="update-summary">
        <div>
          <h3>{{ t('当前版本') }} <code>{{ update?.current || t('开发版') }}</code></h3>
          <p v-if="update?.supported" class="muted">{{ t(update.preview ? '预发布通道' : '正式发布通道') }} · GitHub Releases</p>
        </div>
        <button class="action outline" type="button" :disabled="busy || !update?.supported" @click="run('Check')">
          <RefreshCw :class="{ spinning: stage === 'checking' }" /> {{ t('检查更新') }}
        </button>
      </div>
      <p v-if="update?.supported" class="update-status" role="status">
        <CircleCheck v-if="stage === 'current' || stage === 'ready'" class="success" aria-hidden="true" />
        {{ t(status) }} <code v-if="update.latest">{{ update.latest }}</code>
        <small v-if="stage === 'ready' && update.route" class="muted">· {{ t(route) }}</small>
      </p>
      <button v-if="update?.latest" class="quiet-icon update-notes" type="button" @click="openNotes"><ExternalLink /> {{ t('发行说明') }}</button>
      <p v-else class="muted">{{ t('此构建版本不支持自动更新。') }}</p>
      <div v-if="stage === 'downloading'" class="update-progress">
        <progress :value="progress" max="100" :aria-label="t('更新下载进度')" />
        <span>{{ t(route) }}<template v-if="progress !== undefined"> · {{ progress }}%</template></span>
      </div>
      <div v-if="stage === 'available' || stage === 'ready'" class="update-summary">
        <p v-if="stage === 'ready' && blocked" class="muted">{{ t('请在任务和验证结束后重启更新') }}</p>
        <button v-if="stage === 'available'" class="action outline" type="button" @click="run('Download')"><Download /> {{ t('下载更新') }}</button>
        <button v-else class="action primary" type="button" :disabled="blocked" @click="run('Install')"><RotateCw /> {{ t('重启并更新') }}</button>
      </div>
      <p v-if="update?.lastChecked" class="muted">{{ t('上次检查') }} · {{ formatDate(update.lastChecked) }}</p>
      <p v-if="localError || update?.error" class="failure" role="alert">{{ t(localError || update?.error || '') }}</p>
    </section>
    <div class="update-summary">
      <div>
        <h3>{{ t('自动检查和下载') }}</h3>
        <p class="muted">{{ t('启动后检查更新。下载完成后，由你选择何时重启安装。') }}</p>
      </div>
      <button class="update-switch" type="button" role="switch" :aria-label="t('自动检查和下载')"
        :aria-checked="!!update?.preferences.automatic" :disabled="!update?.supported || saving || busy"
        @click="preference({ automatic: !update?.preferences.automatic })"></button>
    </div>
    <div class="update-source">
      <h3>{{ t('下载线路') }}</h3>
      <div class="settings-segmented" role="group" :aria-label="t('下载线路')">
        <button type="button" :aria-pressed="update?.preferences.source === 'github'" :disabled="!update?.supported || saving || busy"
          @click="preference({ source: 'github' })">{{ t('GitHub 直连') }}</button>
        <button type="button" :aria-pressed="update?.preferences.source === 'china'" :disabled="!update?.supported || saving || busy"
          @click="preference({ source: 'china' })">{{ t('国内加速') }}</button>
      </div>
      <p v-if="update?.preferences.source === 'china'" class="muted">{{ t('通过 GHFast 下载，失败时自动回退 GitHub。版本信息和 SHA-256 校验值均来自 GitHub。') }}</p>
    </div>
  </section>
</template>

<style scoped>
.update-card { display: grid; gap: 8px; padding: 12px; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); }
.update-summary { display: flex; align-items: center; justify-content: space-between; gap: 7px 12px; flex-wrap: wrap; }
.update-summary h3 { display: flex; align-items: center; gap: 7px; }
.update-card p, .update-summary p, .update-source p { font-size: 12px; overflow-wrap: anywhere; }
.update-summary h3 + p { margin-top: 3px; }
.update-status { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.update-status svg { width: 14px; height: 14px; }
.update-notes { display: inline-flex; gap: 5px; width: auto; padding-inline: 5px; justify-self: start; font-size: 12px; }
.update-notes svg { width: 13px; height: 13px; }
.update-source { display: grid; gap: 6px; }
.update-progress { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 8px; font-size: 11px; color: var(--muted); }
.update-progress progress { width: 100%; height: 6px; accent-color: var(--active); }
.update-switch { position: relative; flex: none; width: 36px; height: 20px; border: 1px solid var(--line-strong); border-radius: 12px; background: var(--hover); }
.update-switch::before { content: ""; display: block; position: absolute; inset: 2px auto auto 2px; width: 14px; height: 14px; border-radius: 50%; background: var(--muted); transition: transform var(--motion); }
.update-switch[aria-checked="true"] { background: var(--tint); border-color: var(--active); }
.update-switch[aria-checked="true"]::before { background: var(--active); transform: translateX(16px); }
</style>
