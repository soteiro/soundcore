<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { HeadphonesService as Svc, UpdateService } from '../bindings/soundcore'
import type { Catalog, Snapshot, UpdateState } from '../bindings/soundcore/models'
import type { BluetoothDevice } from '../bindings/soundcore/internal/q30/models'
import EqualizerPanel from './components/EqualizerPanel.vue'
import HeadphonesArt from './components/HeadphonesArt.vue'
import UpdateBanner from './components/UpdateBanner.vue'

const snap = ref<Snapshot>({
  connected: false,
  connecting: false,
  address: '',
  name: '',
  batteryPercent: -1,
  state: null,
  error: '',
})
const catalog = ref<Catalog | null>(null)
const devices = ref<BluetoothDevice[]>([])
const scanning = ref(false)
const toast = ref('')
let toastTimer: ReturnType<typeof setTimeout> | undefined
let offState: (() => void) | undefined
let offUpdate: (() => void) | undefined
const update = ref<UpdateState | null>(null)

const st = computed(() => snap.value.state)

function showError(err: unknown) {
  const msg = err instanceof Error ? err.message : String(err)
  toast.value = msg.replace(/^.*?Error:\s*/, '')
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (toast.value = ''), 6000)
}

async function run(fn: () => Promise<unknown>) {
  try {
    await fn()
  } catch (e) {
    showError(e)
  }
}

async function refreshDevices() {
  scanning.value = true
  try {
    devices.value = (await Svc.ListDevices()) ?? []
  } catch (e) {
    showError(e)
  } finally {
    scanning.value = false
  }
}

async function connect(d: BluetoothDevice) {
  try {
    await Svc.Connect(d.address, d.name)
  } catch {
    // El error queda en snap.error y se muestra en la pantalla de conexión.
  }
}

async function disconnect() {
  await run(() => Svc.Disconnect())
  refreshDevices()
}

onMounted(async () => {
  offState = Events.On('headphones:state', (ev) => {
    snap.value = ev.data as Snapshot
    if (!snap.value.connected && !snap.value.connecting) refreshDevices()
  })
  offUpdate = Events.On('update:state', (ev) => (update.value = ev.data as UpdateState))
  update.value = await UpdateService.State()
  catalog.value = await Svc.Catalog()
  snap.value = await Svc.Status()
  if (snap.value.connected) return
  await refreshDevices()
  // Conectar solo si hay unos Soundcore activos.
  const auto = devices.value.find((d) => d.supported && d.connected)
  if (auto) connect(auto)
})
onUnmounted(() => {
  offState?.()
  offUpdate?.()
})

// ---- Estado derivado ----

const battery = computed(() => {
  if (snap.value.batteryPercent >= 0) return snap.value.batteryPercent
  if (st.value) return Math.min(100, st.value.batteryLevel * 20)
  return -1
})
const batteryTone = computed(() => (battery.value <= 20 ? 'low' : battery.value <= 40 ? 'mid' : 'ok'))

const ambientModes = [
  { id: 0, name: 'Cancelación de ruido', short: 'Cancelación' },
  { id: 2, name: 'Normal', short: 'Normal' },
  { id: 1, name: 'Transparencia', short: 'Transparencia' },
]
const ncModes = [
  { id: 0, name: 'Transporte', desc: 'Máxima reducción para avión, bus y metro' },
  { id: 2, name: 'Interior', desc: 'Atenúa voces y ruido de oficina' },
  { id: 1, name: 'Exterior', desc: 'Reduce tráfico y viento sin aislarte del todo' },
]
const ambientDesc: Record<number, string> = {
  0: 'Bloquea el ruido de tu entorno.',
  1: 'Deja pasar el sonido exterior para escuchar lo que pasa alrededor.',
  2: 'Sin procesamiento: el sonido tal como sale de los drivers.',
}

const presetName = computed(() => {
  const eq = st.value?.equalizer
  if (!eq || !catalog.value) return ''
  if (eq.presetId === catalog.value.customPresetId) return 'Personalizado'
  return (catalog.value.presets ?? []).find((p) => p.id === eq.presetId)?.name ?? `Perfil ${eq.presetId}`
})

const modeLabel = computed(() => {
  const m = st.value?.soundModes
  if (!m) return ''
  const a = ambientModes.find((x) => x.id === m.ambient)?.name ?? ''
  if (m.ambient !== 0) return a
  return `${a} · ${ncModes.find((x) => x.id === m.noiseCanceling)?.name ?? ''}`
})

const otherDevices = computed(() => devices.value.filter((d) => !d.supported))
const soundcoreDevices = computed(() => devices.value.filter((d) => d.supported))

// ---- Actualizaciones ----

const updateText = computed(() => {
  const u = update.value
  if (!u) return ''
  switch (u.status) {
    case 'checking':
      return 'Buscando…'
    case 'uptodate':
      return u.dev ? `Último release: ${u.latest}` : 'Estás al día'
    case 'available':
      return u.dev ? `Último release: ${u.latest}` : `${u.latest} disponible`
    case 'downloading':
    case 'installing':
      return 'Actualizando…'
    case 'installed':
      return 'Lista para reiniciar'
    case 'error':
      return u.error
  }
  return ''
})
const checkingUpdates = computed(() => update.value?.status === 'checking')
const checkUpdates = () => run(() => UpdateService.Check())

// ---- Acciones ----

const setAmbient = (id: number) => run(() => Svc.SetAmbientMode(id))
const setNC = (id: number) => run(() => Svc.SetNoiseCancelingMode(id))
const setPreset = (id: number) => run(() => Svc.SetEqualizerPreset(id))
const setCustom = (bands: number[]) => run(() => Svc.SetCustomEqualizer(bands))

function toggleAutoOff() {
  const a = st.value?.autoPowerOff
  if (a) run(() => Svc.SetAutoPowerOff(!a.enabled, a.index))
}
function setAutoOffIndex(ev: Event) {
  const a = st.value?.autoPowerOff
  const i = Number((ev.target as HTMLSelectElement).value)
  if (a) run(() => Svc.SetAutoPowerOff(a.enabled, i))
}
</script>

<template>
  <div class="shell">
    <header class="topbar">
      <div class="brand">
        <span class="dot" :class="{ on: snap.connected, busy: snap.connecting }" />
        <span>{{ snap.connected ? snap.name : 'Soundcore Q30' }}</span>
        <span v-if="snap.connected" class="sub">{{ modeLabel }}</span>
      </div>
      <div v-if="snap.connected" class="top-actions">
        <button class="ghost" @click="run(() => Svc.Refresh())">Actualizar</button>
        <button class="ghost" @click="disconnect">Desconectar</button>
      </div>
    </header>

    <UpdateBanner v-if="update" :update="update" @error="showError" />

    <!-- Conectado -->
    <main v-if="snap.connected && st && catalog" class="grid">
      <aside class="card device">
        <HeadphonesArt :mode="st.soundModes.ambient" />
        <div class="battery" :class="batteryTone">
          <div class="battery-row">
            <span class="big">{{ battery >= 0 ? battery : '—' }}<small>%</small></span>
            <span v-if="st.charging" class="pill charging">Cargando</span>
          </div>
          <div class="bar"><div :style="{ width: `${Math.max(battery, 0)}%` }" /></div>
          <span class="caption">Batería</span>
        </div>

        <dl class="info">
          <div><dt>Ecualizador</dt><dd>{{ presetName }}</dd></div>
          <div><dt>Firmware</dt><dd>{{ st.firmware || '—' }}</dd></div>
          <div><dt>N.º de serie</dt><dd class="mono">{{ st.serial || '—' }}</dd></div>
          <div v-if="st.dualConnections !== null">
            <dt>Conexión múltiple</dt><dd>{{ st.dualConnections ? 'Activada' : 'Desactivada' }}</dd>
          </div>
          <div><dt>Dirección</dt><dd class="mono">{{ snap.address }}</dd></div>
          <div><dt>Versión de la app</dt><dd>{{ catalog.appVersion }}</dd></div>
        </dl>

        <div class="app-update">
          <button class="ghost" :disabled="checkingUpdates" @click="checkUpdates">Buscar actualizaciones</button>
          <span v-if="updateText" :class="{ err: update?.status === 'error' }">{{ updateText }}</span>
        </div>
      </aside>

      <div class="controls">
        <section class="card">
          <h2>Modo de sonido</h2>
          <p class="hint">{{ ambientDesc[st.soundModes.ambient] }}</p>
          <div class="segmented" role="radiogroup" aria-label="Modo de sonido">
            <button
              v-for="m in ambientModes"
              :key="m.id"
              role="radio"
              :aria-checked="st.soundModes.ambient === m.id"
              :class="{ active: st.soundModes.ambient === m.id }"
              @click="setAmbient(m.id)"
            >
              {{ m.short }}
            </button>
          </div>

          <div class="nc" :class="{ dim: st.soundModes.ambient !== 0 }">
            <span class="label">Tipo de cancelación</span>
            <div class="nc-options" role="radiogroup" aria-label="Tipo de cancelación">
              <button
                v-for="m in ncModes"
                :key="m.id"
                role="radio"
                :aria-checked="st.soundModes.noiseCanceling === m.id"
                :class="{ active: st.soundModes.noiseCanceling === m.id }"
                @click="setNC(m.id)"
              >
                <strong>{{ m.name }}</strong>
                <span>{{ m.desc }}</span>
              </button>
            </div>
          </div>
        </section>

        <EqualizerPanel :equalizer="st.equalizer" :catalog="catalog" @preset="setPreset" @custom="setCustom" />

        <section v-if="st.autoPowerOff" class="card row-card">
          <div>
            <h2>Apagado automático</h2>
            <p class="hint">Apaga los audífonos si no hay conexión durante un tiempo.</p>
          </div>
          <div class="row-actions">
            <select
              :value="st.autoPowerOff.index"
              :disabled="!st.autoPowerOff.enabled"
              aria-label="Tiempo de apagado automático"
              @change="setAutoOffIndex"
            >
              <option v-for="(min, i) in catalog.autoPowerOffMinutes ?? []" :key="min" :value="i">{{ min }} min</option>
            </select>
            <button
              class="switch"
              role="switch"
              :aria-checked="st.autoPowerOff.enabled"
              aria-label="Apagado automático"
              :class="{ on: st.autoPowerOff.enabled }"
              @click="toggleAutoOff"
            >
              <span />
            </button>
          </div>
        </section>
      </div>
    </main>

    <!-- Sin conexión -->
    <main v-else class="connect">
      <div class="connect-box">
        <HeadphonesArt :mode="2" :idle="!snap.connecting" />
        <template v-if="snap.connecting">
          <h1>Conectando con {{ snap.name || 'los audífonos' }}…</h1>
          <p class="hint">Abriendo el canal de control por Bluetooth.</p>
          <div class="spinner" role="status" aria-label="Conectando" />
        </template>
        <template v-else>
          <h1>Elige tus audífonos</h1>
          <p class="hint">Deben estar emparejados con este equipo y encendidos.</p>

          <div v-if="snap.error" class="error-box" role="alert">{{ snap.error }}</div>

          <ul class="devices">
            <li v-for="d in soundcoreDevices" :key="d.address">
              <div>
                <strong>{{ d.name }}</strong>
                <span class="mono">{{ d.address }}</span>
              </div>
              <span class="pill" :class="{ ok: d.connected }">{{ d.connected ? 'Conectado' : 'Desconectado' }}</span>
              <button class="primary" @click="connect(d)">Abrir</button>
            </li>
            <li v-if="!soundcoreDevices.length && !scanning" class="empty">
              No encontré audífonos Soundcore emparejados. Emparéjalos desde la configuración de Bluetooth del sistema y
              pulsa «Buscar de nuevo».
            </li>
          </ul>

          <details v-if="otherDevices.length" class="others">
            <summary>Otros dispositivos emparejados ({{ otherDevices.length }})</summary>
            <ul>
              <li v-for="d in otherDevices" :key="d.address">
                {{ d.name }} <span class="mono">{{ d.address }}</span>
              </li>
            </ul>
          </details>

          <button class="ghost" :disabled="scanning" @click="refreshDevices">
            {{ scanning ? 'Buscando…' : 'Buscar de nuevo' }}
          </button>
        </template>
      </div>
      <footer v-if="catalog" class="version-foot">
        <span>Versión {{ catalog.appVersion }}</span>
        <button class="link" :disabled="checkingUpdates" @click="checkUpdates">Buscar actualizaciones</button>
        <span v-if="updateText" :class="{ err: update?.status === 'error' }">{{ updateText }}</span>
      </footer>
    </main>

    <Transition name="toast">
      <div v-if="toast" class="toast" role="alert" @click="toast = ''">{{ toast }}</div>
    </Transition>
  </div>
</template>

<style>
.card {
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--radius);
  padding: 20px 22px;
}
h1, h2 { margin: 0; font-weight: 600; letter-spacing: -0.01em; }
h1 { font-size: 20px; }
h2 { font-size: 15px; }
.hint { margin: 4px 0 0; color: var(--muted); font-size: 13px; line-height: 1.45; }
.mono { font-family: ui-monospace, "JetBrains Mono", Menlo, monospace; font-size: 12px; }

button.ghost,
button.primary {
  border-radius: var(--radius-sm);
  padding: 7px 14px;
  border: 1px solid var(--line);
  background: var(--surface-2);
  transition: background 0.15s;
}
button.ghost:hover:not(:disabled) { background: var(--surface-3); }
button.primary { background: var(--accent); color: #04121c; border-color: transparent; font-weight: 600; }
button.primary:hover { filter: brightness(1.08); }
button:disabled { opacity: 0.45; cursor: default; }

.pill {
  font-size: 11.5px;
  padding: 3px 9px;
  border-radius: 99px;
  background: var(--surface-3);
  color: var(--muted);
}
.pill.ok { background: rgba(74, 222, 128, 0.12); color: var(--ok); }
</style>

<style scoped>
.shell { height: 100%; display: flex; flex-direction: column; }

.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 24px;
  border-bottom: 1px solid var(--line);
  min-height: 58px;
}
.brand { display: flex; align-items: center; gap: 10px; font-weight: 600; }
.brand .sub { color: var(--muted); font-weight: 500; font-size: 13px; }
.dot { width: 8px; height: 8px; border-radius: 50%; background: var(--faint); }
.dot.on { background: var(--ok); box-shadow: 0 0 0 4px rgba(74, 222, 128, 0.15); }
.dot.busy { background: var(--warn); animation: pulse 1s infinite alternate; }
.top-actions { display: flex; gap: 8px; }

.grid {
  flex: 1;
  overflow: auto;
  display: grid;
  grid-template-columns: 270px 1fr;
  gap: 18px;
  padding: 20px 24px 28px;
  align-items: start;
}
.controls { display: flex; flex-direction: column; gap: 18px; min-width: 0; }

/* Tarjeta de dispositivo */
.device { position: sticky; top: 0; display: flex; flex-direction: column; gap: 18px; }
.battery { display: flex; flex-direction: column; gap: 8px; }
.battery-row { display: flex; align-items: baseline; justify-content: space-between; }
.big { font-size: 34px; font-weight: 600; letter-spacing: -0.03em; font-variant-numeric: tabular-nums; }
.big small { font-size: 16px; color: var(--muted); margin-left: 2px; }
.bar { height: 6px; background: var(--surface-3); border-radius: 6px; overflow: hidden; }
.bar div { height: 100%; background: var(--ok); border-radius: 6px; transition: width 0.4s; }
.battery.mid .bar div { background: var(--warn); }
.battery.low .bar div { background: var(--danger); }
.battery.low .big { color: var(--danger); }
.caption { font-size: 12px; color: var(--faint); }
.pill.charging { background: rgba(255, 181, 71, 0.14); color: var(--warn); }

.info { margin: 0; display: flex; flex-direction: column; border-top: 1px solid var(--line); }
.info > div {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--line);
  font-size: 13px;
}
.info dt { color: var(--muted); }
.info dd { margin: 0; text-align: right; user-select: text; -webkit-user-select: text; }

.app-update { display: flex; flex-direction: column; align-items: flex-start; gap: 6px; font-size: 12.5px; color: var(--muted); }
.app-update .err, .version-foot .err { color: #ffb3b3; }

/* Modo de sonido */
.segmented {
  margin-top: 16px;
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  background: var(--surface-2);
  border-radius: 11px;
  padding: 4px;
  gap: 4px;
}
.segmented button {
  border: 0;
  background: transparent;
  padding: 10px 8px;
  border-radius: 8px;
  color: var(--muted);
  transition: background 0.15s, color 0.15s;
}
.segmented button:hover { color: var(--text); }
.segmented button.active { background: var(--surface-3); color: var(--text); box-shadow: inset 0 0 0 1px var(--line); }

.nc { margin-top: 18px; transition: opacity 0.2s; }
.nc.dim { opacity: 0.5; }
.nc .label { font-size: 12.5px; color: var(--muted); }
.nc-options { margin-top: 8px; display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; }
.nc-options button {
  text-align: left;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 13px;
  border-radius: 11px;
  border: 1px solid var(--line);
  background: transparent;
  transition: border-color 0.15s, background 0.15s;
}
.nc-options button:hover { background: var(--surface-2); }
.nc-options button span { font-size: 12px; color: var(--muted); line-height: 1.4; }
.nc-options button.active { border-color: var(--accent); background: var(--accent-soft); }
.nc-options button.active strong { color: var(--accent); }

/* Apagado automático */
.row-card { display: flex; justify-content: space-between; align-items: center; gap: 16px; }
.row-actions { display: flex; align-items: center; gap: 12px; flex-shrink: 0; }
.switch {
  width: 42px;
  height: 24px;
  border-radius: 99px;
  border: 0;
  padding: 0;
  background: var(--surface-3);
  position: relative;
  transition: background 0.2s;
}
.switch span {
  position: absolute;
  top: 3px;
  left: 3px;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: var(--text);
  transition: transform 0.2s;
}
.switch.on { background: var(--accent); }
.switch.on span { transform: translateX(18px); background: #04121c; }

/* Pantalla de conexión */
.connect { flex: 1; overflow: auto; display: flex; flex-direction: column; align-items: center; padding: 24px; }
.connect-box { margin: auto 0; }
.version-foot { display: flex; align-items: center; gap: 10px; font-size: 12.5px; color: var(--faint); padding-top: 18px; }
.version-foot button.link { background: none; border: 0; padding: 4px 6px; color: var(--muted); border-radius: 6px; }
.version-foot button.link:hover:not(:disabled) { color: var(--text); background: rgba(255, 255, 255, 0.05); }
.connect-box {
  width: min(460px, 100%);
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 10px;
}
.connect-box > .hint { margin-bottom: 8px; }
.error-box {
  width: 100%;
  padding: 11px 14px;
  border-radius: var(--radius-sm);
  background: rgba(255, 107, 107, 0.1);
  border: 1px solid rgba(255, 107, 107, 0.25);
  color: #ffb3b3;
  font-size: 13px;
  text-align: left;
  line-height: 1.45;
}
.devices { list-style: none; margin: 4px 0; padding: 0; width: 100%; display: flex; flex-direction: column; gap: 8px; }
.devices li {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  text-align: left;
}
.devices li > div { flex: 1; display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.devices li .mono { color: var(--faint); }
.devices li.empty { color: var(--muted); font-size: 13px; line-height: 1.5; }
.others { width: 100%; text-align: left; color: var(--muted); font-size: 13px; }
.others summary { cursor: pointer; padding: 6px 0; }
.others ul { margin: 4px 0 8px; padding-left: 18px; line-height: 1.8; }
.others .mono { color: var(--faint); margin-left: 6px; }

.spinner {
  margin-top: 10px;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  border: 3px solid var(--surface-3);
  border-top-color: var(--accent);
  animation: spin 0.8s linear infinite;
}

.toast {
  position: fixed;
  left: 50%;
  bottom: 22px;
  transform: translateX(-50%);
  max-width: min(560px, calc(100% - 40px));
  background: #2a1d20;
  border: 1px solid rgba(255, 107, 107, 0.3);
  color: #ffd0d0;
  padding: 11px 16px;
  border-radius: var(--radius-sm);
  font-size: 13px;
  line-height: 1.45;
  box-shadow: 0 10px 30px rgba(0, 0, 0, 0.45);
  cursor: pointer;
}
.toast-enter-active, .toast-leave-active { transition: opacity 0.2s, transform 0.2s; }
.toast-enter-from, .toast-leave-to { opacity: 0; transform: translate(-50%, 8px); }

@keyframes spin { to { transform: rotate(360deg); } }
@keyframes pulse { to { opacity: 0.4; } }
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { animation-duration: 0.01ms !important; transition-duration: 0.01ms !important; }
}

@media (max-width: 860px) {
  .grid { grid-template-columns: 1fr; }
  .device { position: static; }
}
</style>
