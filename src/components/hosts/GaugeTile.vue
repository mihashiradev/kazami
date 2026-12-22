<script setup>
import { computed } from 'vue'

// A summary tile with a ring indicator (like the dials in NetData).
// ratio is the fill 0…1; level is ok | warn | crit.
const props = defineProps({
  label: { type: String, required: true },
  value: { type: String, required: true },
  unit: { type: String, default: '' },
  sub: { type: String, default: '' },
  ratio: { type: Number, default: null },
  level: { type: String, default: 'ok' },
})

const R = 22
const C = 2 * Math.PI * R
// The ring is 3/4 of a circle, open at the bottom
const ARC = C * 0.75
const target = computed(() => Math.min(1, Math.max(0, props.ratio ?? 0)))
</script>

<template>
  <div class="gauge" :class="`is-${level}`">
    <svg v-if="ratio != null" class="gauge__ring" viewBox="0 0 56 56" aria-hidden="true">
      <circle cx="28" cy="28" :r="R" class="gauge__track" :stroke-dasharray="`${ARC} ${C}`" />
      <circle v-if="target > 0" cx="28" cy="28" :r="R" class="gauge__fill" :stroke-dasharray="`${ARC * target} ${C}`" />
    </svg>
    <div class="gauge__text">
      <span class="gauge__label">{{ label }}</span>
      <span class="gauge__value tnum">{{ value }}<small v-if="unit && value !== '—'">{{ unit }}</small></span>
      <span v-if="sub" class="gauge__sub tnum">{{ sub }}</span>
    </div>
  </div>
</template>

<style scoped>
.gauge {
  --level: var(--color-ink-black);
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 14px 16px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.gauge.is-warn {
  --level: var(--status-warn);
}

.gauge.is-crit {
  --level: var(--status-crit);
}

.gauge__ring {
  width: 52px;
  height: 52px;
  flex: none;
  transform: rotate(135deg);
}

.gauge__track,
.gauge__fill {
  fill: none;
  stroke-width: 5;
  stroke-linecap: round;
}

.gauge__track {
  stroke: var(--line);
}

.gauge__fill {
  stroke: var(--level);
  transition: stroke 0.3s, stroke-dasharray 0.6s var(--ease-out);
}

.gauge.is-ok .gauge__fill {
  stroke: var(--series-1);
}

.gauge__text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.gauge__label {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.gauge__value {
  font-size: 22px;
  font-weight: 500;
  letter-spacing: -0.4px;
  line-height: 1.25;
  color: var(--level);
  white-space: nowrap;
}

.gauge__value small {
  margin-left: 3px;
  font-size: 12px;
  font-weight: 400;
  letter-spacing: 0;
  color: var(--color-ash-gray);
}

.gauge__sub {
  font-size: 11.5px;
  color: var(--color-ash-gray);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
