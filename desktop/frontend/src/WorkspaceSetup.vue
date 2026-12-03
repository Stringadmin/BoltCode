<script setup lang="ts">
import { ArrowRight, Check, Cpu, FolderOpen, MessageSquare } from '@lucide/vue'
import { t } from './i18n'

defineProps<{ project: string; model: string; busy: boolean }>()
const emit = defineEmits<{ folder: []; models: [] }>()
</script>

<template>
  <div class="empty workspace-setup">
    <div class="empty-mark"><img src="/icon.png" alt=""></div>
    <h2>{{ t('开始使用 BoltCode') }}</h2>
    <ol class="setup-steps" :aria-label="t('初次设置')">
      <li :data-current="!project || undefined">
        <span class="setup-step-icon"><Check v-if="project" class="success" /><FolderOpen v-else /></span>
        <div><strong>{{ t('打开一个项目') }}</strong>
          <small>{{ project || t('可以选择空文件夹或 Git 仓库。') }}</small></div>
        <button v-if="!project" class="action outline" type="button" :disabled="busy" @click="emit('folder')">
          {{ t('打开文件夹') }} <ArrowRight />
        </button>
      </li>
      <li :data-current="project && !model ? true : undefined">
        <span class="setup-step-icon"><Check v-if="model" class="success" /><Cpu v-else /></span>
        <div><strong>{{ t('配置编程模型') }}</strong>
          <small>{{ model || t('添加 API 渠道，选择模型并测试连接。') }}</small></div>
        <button v-if="!model" class="action outline" type="button" :disabled="busy" @click="emit('models')">
          {{ t('配置模型') }} <ArrowRight />
        </button>
      </li>
      <li>
        <span class="setup-step-icon"><MessageSquare /></span>
        <div><strong>{{ t('发送第一条消息') }}</strong>
          <small>{{ t('可以先让 Agent 熟悉项目，或描述一个小改动。') }}</small></div>
      </li>
    </ol>
  </div>
</template>
