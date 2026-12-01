<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { native } from './native'
const props = defineProps<{ chatId: string; checkId: string; imageId: string; label: string }>()
const src = ref('')
const failed = ref(false)
onMounted(async () => {
  try { src.value = await native<string>('BrowserScreenshot', props.chatId, props.checkId, props.imageId) }
  catch { failed.value = true }
})
</script>

<template>
  <img v-if="src" :src="src" class="browser-screenshot" :alt="label + '网页验收截图'" />
  <small v-else role="status">{{ failed ? '本地截图不可用' : '加载截图…' }}</small>
</template>
