<script setup lang="ts">
import { computed, ref } from 'vue'
import { Browser } from '@wailsio/runtime'
import { UpdateService } from '../../bindings/soundcore'
import type { UpdateState } from '../../bindings/soundcore/models'

const props = defineProps<{ update: UpdateState }>()
const emit = defineEmits<{ (e: 'error', err: unknown): void }>()

const dismissed = ref('')
const showNotes = ref(false)

const visible = computed(() => {
  const s = props.update.status
  if (s === 'available') return dismissed.value !== props.update.latest
  return s === 'downloading' || s === 'installing' || s === 'installed'
})

const canInstall = computed(() => props.update.method === 'rpm' || props.update.method === 'local')
const pct = computed(() => Math.round(props.update.progress * 100))

// Las notas de release-please vienen en Markdown. Se convierten a una lista
// simple de títulos y viñetas, sin enlaces ni HTML.
type NoteLine = { kind: 'h' | 'li'; text: string }
const notes = computed<NoteLine[]>(() => {
  const out: NoteLine[] = []
  for (const raw of props.update.notes.split('\n')) {
    const line = raw.trim()
    const clean = (s: string) =>
      s
        .replace(/\s*\(\[[0-9a-f]{7,40}\]\([^)]*\)\)/gi, '') // (commit)
        .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1') // [texto](url)
        .replace(/\*\*([^*]+)\*\*/g, '$1')
        .trim()
    if (/^#{3,}\s/.test(line)) out.push({ kind: 'h', text: clean(line.replace(/^#+\s*/, '')) })
    else if (/^[*-]\s/.test(line)) out.push({ kind: 'li', text: clean(line.slice(2)) })
  }
  return out
})

async function call(fn: () => Promise<unknown>) {
  try {
    await fn()
  } catch (e) {
    emit('error', e)
  }
}

// El error de instalación ya queda en update.error y se muestra en el banner.
const install = () => UpdateService.Install().catch(() => {})
const restart = () => call(() => UpdateService.Restart())
const openRelease = () => call(() => Browser.OpenURL(props.update.url))
</script>

<template>
  <Transition name="slide">
    <div v-if="visible" class="update" role="status">
      <div class="row">
        <div class="text">
          <template v-if="update.status === 'available'">
            <strong>Nueva versión {{ update.latest }} disponible</strong>
            <span>Tienes la {{ update.current }}.</span>
          </template>
          <template v-else-if="update.status === 'downloading'">
            <strong>Descargando {{ update.latest }}… {{ pct }}%</strong>
          </template>
          <template v-else-if="update.status === 'installing'">
            <strong>Instalando {{ update.latest }}…</strong>
            <span v-if="update.method === 'rpm'">Autoriza la instalación en el diálogo del sistema.</span>
          </template>
          <template v-else-if="update.status === 'installed'">
            <strong>{{ update.latest }} instalada</strong>
            <span>Reinicia la app para usar la nueva versión.</span>
          </template>
        </div>

        <div class="actions">
          <template v-if="update.status === 'available'">
            <button v-if="notes.length" class="link" @click="showNotes = !showNotes">
              {{ showNotes ? 'Ocultar novedades' : 'Ver novedades' }}
            </button>
            <button class="link" @click="dismissed = update.latest">Ahora no</button>
            <button v-if="canInstall" class="primary" @click="install">
              {{ update.error ? 'Reintentar' : 'Instalar' }}
            </button>
            <button v-else class="primary" @click="openRelease">Abrir en GitHub</button>
          </template>
          <button v-else-if="update.status === 'installed'" class="primary" @click="restart">Reiniciar ahora</button>
        </div>
      </div>

      <div v-if="update.status === 'downloading'" class="progress">
        <div :style="{ width: `${pct}%` }" />
      </div>
      <div v-else-if="update.status === 'installing'" class="progress indeterminate"><div /></div>

      <p v-if="update.status === 'available' && update.error" class="err">{{ update.error }}</p>

      <div v-if="showNotes && update.status === 'available'" class="notes">
        <template v-for="(n, i) in notes" :key="i">
          <h4 v-if="n.kind === 'h'">{{ n.text }}</h4>
          <p v-else class="li">{{ n.text }}</p>
        </template>
      </div>
    </div>
  </Transition>
</template>

<style scoped>
.update {
  margin: 14px 24px 0;
  padding: 12px 16px;
  border-radius: var(--radius-sm);
  background: var(--accent-soft);
  border: 1px solid rgba(76, 194, 255, 0.28);
}
.row { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
.text { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 10px; font-size: 13.5px; }
.text span { color: var(--muted); font-size: 13px; }
.actions { display: flex; align-items: center; gap: 6px; flex-shrink: 0; }
button.link {
  background: none;
  border: 0;
  padding: 6px 8px;
  border-radius: 7px;
  color: var(--muted);
}
button.link:hover { color: var(--text); background: rgba(255, 255, 255, 0.05); }

.progress {
  margin-top: 10px;
  height: 4px;
  background: rgba(255, 255, 255, 0.08);
  border-radius: 4px;
  overflow: hidden;
}
.progress div { height: 100%; background: var(--accent); transition: width 0.2s; }
.progress.indeterminate div { width: 35%; animation: slide 1.1s ease-in-out infinite alternate; }

.err { margin: 8px 0 0; color: #ffb3b3; font-size: 12.5px; }

.notes {
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
  max-height: 180px;
  overflow: auto;
  font-size: 13px;
  user-select: text;
  -webkit-user-select: text;
}
.notes h4 { margin: 8px 0 4px; font-size: 12.5px; color: var(--accent); font-weight: 600; }
.notes h4:first-child { margin-top: 0; }
.notes .li { margin: 3px 0; padding-left: 14px; position: relative; color: var(--text); line-height: 1.45; }
.notes .li::before { content: '•'; position: absolute; left: 2px; color: var(--muted); }

.slide-enter-active, .slide-leave-active { transition: opacity 0.2s, transform 0.2s; }
.slide-enter-from, .slide-leave-to { opacity: 0; transform: translateY(-6px); }

@keyframes slide { from { transform: translateX(-10%); } to { transform: translateX(200%); } }
</style>
