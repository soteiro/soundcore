<script setup lang="ts">
import { computed, ref } from 'vue'

// Valor en décimas de dB.
const props = defineProps<{
  modelValue: number
  min: number
  max: number
  label: string
  disabled?: boolean
}>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: number): void
  (e: 'commit'): void
}>()

const track = ref<HTMLElement | null>(null)
const dragging = ref(false)

// 0 dB queda al centro; el recorrido es simétrico.
const pct = computed(() => (props.modelValue - props.min) / (props.max - props.min))
const zeroPct = computed(() => (0 - props.min) / (props.max - props.min))
const fillStyle = computed(() => {
  const a = Math.min(pct.value, zeroPct.value)
  const b = Math.max(pct.value, zeroPct.value)
  return { bottom: `${a * 100}%`, height: `${(b - a) * 100}%` }
})
const db = computed(() => {
  const v = props.modelValue / 10
  return (v > 0 ? '+' : '') + v.toFixed(1)
})

function setFromPointer(ev: PointerEvent) {
  const el = track.value
  if (!el) return
  const r = el.getBoundingClientRect()
  const ratio = 1 - Math.min(1, Math.max(0, (ev.clientY - r.top) / r.height))
  // Pasos de 0,5 dB al arrastrar.
  let v = Math.round((props.min + ratio * (props.max - props.min)) / 5) * 5
  v = Math.max(props.min, Math.min(props.max, v))
  if (v !== props.modelValue) emit('update:modelValue', v)
}

function onDown(ev: PointerEvent) {
  if (props.disabled) return
  dragging.value = true
  ;(ev.currentTarget as HTMLElement).setPointerCapture(ev.pointerId)
  setFromPointer(ev)
}
function onMove(ev: PointerEvent) {
  if (dragging.value) setFromPointer(ev)
}
function onUp() {
  if (!dragging.value) return
  dragging.value = false
  emit('commit')
}

function onKey(ev: KeyboardEvent) {
  if (props.disabled) return
  const step = ev.shiftKey ? 10 : 5
  let v = props.modelValue
  if (ev.key === 'ArrowUp' || ev.key === 'ArrowRight') v += step
  else if (ev.key === 'ArrowDown' || ev.key === 'ArrowLeft') v -= step
  else if (ev.key === 'Home') v = props.max
  else if (ev.key === 'End') v = props.min
  else if (ev.key === '0') v = 0
  else return
  ev.preventDefault()
  v = Math.max(props.min, Math.min(props.max, v))
  emit('update:modelValue', v)
  emit('commit')
}

function reset() {
  if (props.disabled) return
  emit('update:modelValue', 0)
  emit('commit')
}
</script>

<template>
  <div class="band" :class="{ disabled, dragging }">
    <span class="value" :class="{ pos: modelValue > 0, neg: modelValue < 0 }">{{ db }}</span>
    <div
      ref="track"
      class="hit"
      role="slider"
      :tabindex="disabled ? -1 : 0"
      :aria-label="`Banda ${label}`"
      :aria-valuemin="min / 10"
      :aria-valuemax="max / 10"
      :aria-valuenow="modelValue / 10"
      :aria-valuetext="`${db} dB`"
      @pointerdown="onDown"
      @pointermove="onMove"
      @pointerup="onUp"
      @pointercancel="onUp"
      @keydown="onKey"
      @dblclick="reset"
    >
      <div class="rail">
        <div class="zero" :style="{ bottom: `${zeroPct * 100}%` }" />
        <div class="fill" :style="fillStyle" />
      </div>
      <div class="thumb" :style="{ bottom: `${pct * 100}%` }" />
    </div>
    <span class="label">{{ label }}</span>
  </div>
</template>

<style scoped>
.band {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.value {
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
  color: var(--muted);
  height: 14px;
}
.value.pos { color: var(--accent); }
.value.neg { color: #c7a2ff; }

.hit {
  position: relative;
  width: 36px;
  height: 170px;
  cursor: ns-resize;
  touch-action: none;
  border-radius: 10px;
}
.disabled .hit { cursor: default; opacity: 0.4; }

.rail {
  position: absolute;
  left: 50%;
  top: 0;
  bottom: 0;
  width: 4px;
  transform: translateX(-50%);
  background: var(--surface-3);
  border-radius: 4px;
}
.zero {
  position: absolute;
  left: -6px;
  right: -6px;
  height: 1px;
  background: var(--faint);
}
.fill {
  position: absolute;
  left: 0;
  right: 0;
  background: var(--accent);
  border-radius: 4px;
}
.thumb {
  position: absolute;
  left: 50%;
  width: 18px;
  height: 18px;
  transform: translate(-50%, 50%);
  background: var(--text);
  border-radius: 50%;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.5);
  transition: transform 0.12s ease;
}
.hit:hover .thumb,
.dragging .thumb { transform: translate(-50%, 50%) scale(1.12); }
.disabled .hit:hover .thumb { transform: translate(-50%, 50%); }

.label {
  font-size: 11.5px;
  color: var(--faint);
  white-space: nowrap;
}
</style>
