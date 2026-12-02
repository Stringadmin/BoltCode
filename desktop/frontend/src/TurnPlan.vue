<script setup lang="ts">
import { computed } from 'vue'
import { ChevronDown, ListChecks } from '@lucide/vue'
import { t } from './i18n'
import type { PlanStep } from './native'

const props = defineProps<{ steps: PlanStep[]; running: boolean }>()
const completed = computed(() => props.steps.filter(step => step.status === 'completed').length)
const activeIndex = computed(() => props.running ? props.steps.findIndex(step => step.status === 'in_progress') : -1)

function state(status: string) {
  if (status === 'completed') return { label: t('已完成'), tone: 'done' }
  if (status === 'in_progress') return props.running
    ? { label: t('进行中'), tone: 'current' }
    : { label: t('未完成'), tone: 'pending' }
  return { label: t('待执行'), tone: 'pending' }
}

const rows = computed(() => props.steps.map(step => ({ text: step.content, ...state(step.status) })))
</script>

<template>
  <details class="turn-plan" :open="running">
    <summary>
      <ListChecks aria-hidden="true" />
      <strong>{{ t('任务计划') }}</strong>
      <span class="plan-count" :aria-label="t('已完成 {0}/{1} 步', completed, steps.length)">{{ completed }}/{{ steps.length }}</span>
      <ChevronDown aria-hidden="true" class="plan-chevron" />
    </summary>
    <div class="plan-steps">
      <progress class="plan-progress" :value="completed" :max="steps.length" :aria-label="t('任务进度')" />
      <ol>
        <li v-for="(row, index) in rows" :key="index" :data-state="row.tone" :aria-current="index === activeIndex ? 'step' : undefined">
          <span aria-hidden="true" class="plan-number">{{ index + 1 }}</span>
          <span class="plan-text">{{ row.text }}</span>
          <span class="plan-status">{{ row.label }}</span>
        </li>
      </ol>
    </div>
  </details>
</template>
