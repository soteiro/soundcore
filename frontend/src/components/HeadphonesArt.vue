<script setup lang="ts">
// mode: 0 = cancelación de ruido, 1 = transparencia, 2 = normal
defineProps<{ mode: number; idle?: boolean }>()
</script>

<template>
  <svg class="art" :class="[`m${mode}`, { idle }]" viewBox="0 0 200 150" aria-hidden="true">
    <!-- Ondas exteriores: se bloquean (cancelación) o atraviesan (transparencia) -->
    <g class="waves left">
      <path d="M22 62 Q14 80 22 98" />
      <path d="M10 54 Q0 80 10 106" />
    </g>
    <g class="waves right">
      <path d="M178 62 Q186 80 178 98" />
      <path d="M190 54 Q200 80 190 106" />
    </g>

    <!-- Diadema -->
    <path class="band" d="M46 86 V70 a54 54 0 0 1 108 0 V86" />
    <path class="band-pad" d="M62 40 a46 40 0 0 1 76 0" />

    <!-- Copas -->
    <g class="cup">
      <rect x="34" y="72" width="30" height="52" rx="13" />
      <rect class="cushion" x="58" y="78" width="10" height="40" rx="5" />
    </g>
    <g class="cup">
      <rect x="136" y="72" width="30" height="52" rx="13" />
      <rect class="cushion" x="132" y="78" width="10" height="40" rx="5" />
    </g>

    <!-- Escudo de cancelación -->
    <ellipse class="shield" cx="100" cy="96" rx="80" ry="44" />
  </svg>
</template>

<style scoped>
.art { width: 100%; max-width: 210px; height: auto; margin: 4px auto 0; display: block; }
.band { fill: none; stroke: var(--surface-3); stroke-width: 7; stroke-linecap: round; }
.band-pad { fill: none; stroke: var(--faint); stroke-width: 3; stroke-linecap: round; opacity: 0.5; }
.cup rect { fill: var(--surface-3); }
.cup .cushion { fill: #353c48; }

.waves path {
  fill: none;
  stroke: var(--faint);
  stroke-width: 2.5;
  stroke-linecap: round;
  opacity: 0;
  transition: opacity 0.3s, stroke 0.3s;
}
.shield {
  fill: none;
  stroke: var(--accent);
  stroke-width: 1.5;
  stroke-dasharray: 3 6;
  opacity: 0;
  transition: opacity 0.3s;
}

/* Cancelación: el escudo aparece y las ondas quedan tenues, fuera. */
.m0 .shield { opacity: 0.7; animation: rotate 18s linear infinite; transform-origin: 100px 96px; }
.m0 .waves path { opacity: 0.25; }
.m0 .cup rect:first-child { fill: #2b3a46; }

/* Transparencia: las ondas entran, en color de acento. */
.m1 .waves path { opacity: 1; stroke: var(--accent); animation: breathe 1.8s ease-in-out infinite alternate; }
.m1 .waves path:nth-child(2) { animation-delay: 0.4s; }

.idle .cup rect:first-child { fill: var(--surface-2); }
.idle .band { stroke: var(--surface-2); }

@keyframes rotate { to { transform: rotate(360deg); } }
@keyframes breathe { from { opacity: 0.35; } to { opacity: 1; } }
@media (prefers-reduced-motion: reduce) {
  .m0 .shield, .m1 .waves path { animation: none; }
}
</style>
