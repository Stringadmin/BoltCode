<script setup lang="ts">
import { t } from './i18n'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

const width = defineModel<number>()
const props = defineProps<{ panelId: string; label: string; minWidth: number; remainingWidth: number }>()
const emit = defineEmits<{ resizing: [active: boolean]; save: [] }>()
const divider = ref<HTMLElement>()
const bodyWidth = ref(0)
const panelWidth = ref(0)
const maximum = computed(() => bodyWidth.value ? Math.max(0, bodyWidth.value - props.remainingWidth) : props.minWidth)
const minimum = computed(() => Math.min(props.minWidth, maximum.value))
const actualWidth = computed(() => clamp(panelWidth.value || minimum.value))

let panel: HTMLElement | null = null
let observer: ResizeObserver | undefined
let drag: { pointer: number; x: number; startWidth: number; previous?: number } | undefined

function clamp(value: number) {
  return Math.min(maximum.value, Math.max(minimum.value, Math.round(value)))
}

function begin(event: PointerEvent) {
  if (!event.isPrimary || event.button !== 0 || drag || !divider.value || !panel) return
  measure()
  drag = {
    pointer: event.pointerId,
    x: event.clientX,
    startWidth: panelWidth.value,
    previous: width.value,
  }
  event.preventDefault()
  divider.value.focus({ preventScroll: true })
  divider.value.setPointerCapture(event.pointerId)
  window.addEventListener('blur', cancelDrag)
  emit('resizing', true)
}

function move(event: PointerEvent) {
  if (!drag || drag.pointer !== event.pointerId) return
  width.value = event.clientX === drag.x ? drag.previous : clamp(drag.startWidth + drag.x - event.clientX)
}

function finish(event: PointerEvent) {
  if (!drag || drag.pointer !== event.pointerId) return
  if (event.type !== 'pointerup') {
    cancelDrag()
    return
  }
  move(event)
  emit('save')
  releaseDrag()
}

function cancelDrag() {
  if (!drag) return
  const pointer = drag.pointer
  width.value = drag.previous
  releaseDrag()
  if (divider.value?.hasPointerCapture(pointer)) divider.value.releasePointerCapture(pointer)
}

function releaseDrag() {
  drag = undefined
  window.removeEventListener('blur', cancelDrag)
  emit('resizing', false)
}

function reset() {
  if (drag) return
  width.value = undefined
  emit('save')
}

function keydown(event: KeyboardEvent) {
  if (drag || event.altKey || event.ctrlKey || event.metaKey) return
  const step = event.shiftKey ? 48 : 16
  const current = clamp(width.value ?? actualWidth.value)
  switch (event.key) {
    case 'ArrowLeft': width.value = clamp(current + step); break
    case 'ArrowRight': width.value = clamp(current - step); break
    case 'Home': width.value = maximum.value; break
    case 'End': width.value = minimum.value; break
    case 'Enter': event.preventDefault(); reset(); return
    default: return
  }
  event.preventDefault()
  emit('save')
}

function measure() {
  const body = divider.value?.parentElement
  if (!body || !panel) return
  bodyWidth.value = body.clientWidth
  panelWidth.value = panel.getBoundingClientRect().width
}

onMounted(() => {
  const body = divider.value?.parentElement
  panel = document.getElementById(props.panelId)
  if (!body || !panel) return
  measure()
  observer = new ResizeObserver(measure)
  observer.observe(body)
  observer.observe(panel)
})

onBeforeUnmount(() => {
  observer?.disconnect()
  cancelDrag()
})
</script>

<template>
  <div ref="divider" class="pane-divider" role="separator" tabindex="0"
    :aria-label="label" aria-orientation="vertical" :aria-controls="panelId"
    :aria-valuemin="minimum" :aria-valuemax="maximum" :aria-valuenow="actualWidth" :aria-valuetext="actualWidth + t(' 像素')"
    :title="t('左右拖动调整宽度 · 双击恢复默认')"
    @pointerdown="begin" @pointermove="move" @pointerup="finish" @pointercancel="finish" @lostpointercapture="finish"
    @dblclick="reset" @keydown="keydown">
    <span aria-hidden="true"></span>
  </div>
</template>
