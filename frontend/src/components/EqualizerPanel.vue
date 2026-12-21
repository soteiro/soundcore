<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import BandSlider from './BandSlider.vue'
import type { Catalog } from '../../bindings/soundcore/models'
import type { Equalizer } from '../../bindings/soundcore/internal/q30/models'

const props = defineProps<{
  equalizer: Equalizer
  catalog: Catalog
  busy?: boolean
}>()
const emit = defineEmits<{
  (e: 'preset', id: number): void
  (e: 'custom', bands: number[]): void
}>()

const draft = ref<number[]>([...props.equalizer.bands])
let editing = false
let commitTimer: ReturnType<typeof setTimeout> | undefined

// Mientras el usuario edita no pisamos sus valores con los del dispositivo.
watch(
  () => props.equalizer.bands,
  (b) => {
    if (!editing) draft.value = [...b]
  },
  { deep: true },
)

const isCustom = computed(() => props.equalizer.presetId === props.catalog.customPresetId)
const selected = computed(() => (isCustom.value ? 'custom' : String(props.equalizer.presetId)))

function onSelect(ev: Event) {
  const v = (ev.target as HTMLSelectElement).value
  if (v === 'custom') emit('custom', draft.value)
  else emit('preset', Number(v))
}

function onInput(i: number, v: number) {
  editing = true
  draft.value[i] = v
}

function commit() {
  clearTimeout(commitTimer)
  commitTimer = setTimeout(() => {
    emit('custom', [...draft.value])
    editing = false
  }, 180)
}

function flatten() {
  draft.value = draft.value.map(() => 0)
  emit('custom', [...draft.value])
}

function hz(f: number) {
  return f >= 1000 ? `${f / 1000}k` : `${f}`
}

// Curva suave que une los puntos de las bandas (coordenadas 0–100).
const curve = computed(() => {
  const n = draft.value.length
  const { minBand: lo, maxBand: hi } = props.catalog
  const pts = draft.value.map((v, i) => [((i + 0.5) / n) * 100, (1 - (v - lo) / (hi - lo)) * 100])
  if (!pts.length) return { line: '', area: '' }
  let d = `M ${pts[0][0]} ${pts[0][1]}`
  for (let i = 1; i < pts.length; i++) {
    const [x0, y0] = pts[i - 1]
    const [x1, y1] = pts[i]
    const cx = (x0 + x1) / 2
    d += ` C ${cx} ${y0}, ${cx} ${y1}, ${x1} ${y1}`
  }
  const zeroY = (1 - (0 - lo) / (hi - lo)) * 100
  const area = `${d} L ${pts[pts.length - 1][0]} ${zeroY} L ${pts[0][0]} ${zeroY} Z`
  return { line: d, area }
})
</script>

<template>
  <section class="card eq">
    <header>
      <div>
        <h2>Ecualizador</h2>
        <p class="hint">Arrastra las bandas para crear tu perfil. Doble clic vuelve una banda a 0 dB.</p>
      </div>
      <div class="actions">
        <select :value="selected" :disabled="busy" aria-label="Perfil de ecualizador" @change="onSelect">
          <option value="custom">Personalizado</option>
          <option v-for="p in catalog.presets ?? []" :key="p.id" :value="String(p.id)">{{ p.name }}</option>
        </select>
        <button class="ghost" :disabled="busy" @click="flatten">Plano</button>
      </div>
    </header>

    <div class="bands" :style="{ gridTemplateColumns: `repeat(${draft.length}, 1fr)` }">
      <svg class="curve" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
        <path :d="curve.area" class="area" />
        <path :d="curve.line" class="line" vector-effect="non-scaling-stroke" />
      </svg>
      <BandSlider
        v-for="(v, i) in draft"
        :key="i"
        :model-value="v"
        :min="catalog.minBand"
        :max="catalog.maxBand"
        :label="hz(catalog.bandHz?.[i] ?? 0)"
        :disabled="busy"
        @update:model-value="onInput(i, $event)"
        @commit="commit"
      />
      <div class="scale" aria-hidden="true"><span>+12 dB</span><span>0</span><span>−12 dB</span></div>
    </div>
  </section>
</template>

<style scoped>
header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  margin-bottom: 18px;
}
.actions { display: flex; gap: 8px; flex-shrink: 0; }
.actions select { min-width: 190px; }

.bands {
  position: relative;
  display: grid;
  gap: 4px;
  padding-right: 52px;
}
/* Alineada con el área de arrastre: 14px del valor + 8px de separación. */
.curve {
  position: absolute;
  left: 0;
  right: 52px;
  top: 22px;
  height: 170px;
  width: calc(100% - 52px);
  pointer-events: none;
  overflow: visible;
}
.curve .line { fill: none; stroke: var(--accent); stroke-width: 1.5; opacity: 0.55; }
.curve .area { fill: var(--accent-soft); opacity: 0.6; }

.scale {
  position: absolute;
  right: 0;
  top: 22px;
  height: 170px;
  width: 44px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  font-size: 10.5px;
  line-height: 1;
  color: var(--faint);
  text-align: right;
  pointer-events: none;
}
.scale span:first-child { transform: translateY(-50%); }
.scale span:last-child { transform: translateY(50%); }
</style>
