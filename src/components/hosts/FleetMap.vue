<script setup>
import { computed, ref } from 'vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { level } from '@/lib/hostRows'
import { hostStatus } from '@/lib/fleet'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// Fleet map: one square per host, to see in a second what is on fire.
// Normal is shades of gray by the metric value, color only for those at thresholds and silent
// agents. Order within a group is by name, so squares do not jump on refresh.
const props = defineProps({
  groups: { type: Array, required: true },
  metric: { type: String, required: true },
})

const LABELS = { cpu: 'CPU', mem: 'RAM', disk: t('hosts.chart.disk'), load: 'Load' }
const hovered = ref(null)

const byName = (a, b) => a.id.localeCompare(b.id, 'en', { numeric: true })
const sorted = computed(() => props.groups.map((g) => ({ ...g, rows: [...g.rows].sort(byName) })))

// Load is normalized by the number of cores, so a shade means the same on 2 and on 64 cores
const intensity = (r) => {
  const v = r[props.metric]
  if (v == null) return 0
  return props.metric === 'load' ? Math.min(100, (v / r.host.cores) * 100) : v
}

const valueText = (r) => {
  const v = r[props.metric]
  if (v == null) return t('hosts.map.noData')
  return props.metric === 'load' ? t('hosts.map.loadValue', { v: num(v, 2), n: r.host.cores }, r.host.cores) : `${num(v, 1)} %`
}

const tileClass = (r) => (r.host.online ? level(props.metric, r[props.metric], r.host) : 'is-off')

const worst = computed(() => {
  const all = props.groups.flatMap((g) => g.rows).filter((r) => r.host.online)
  return all.sort((a, b) => intensity(b) - intensity(a))[0] ?? null
})
const readout = computed(() => hovered.value ?? worst.value)
</script>

<template>
  <div class="fleet-map">
    <div class="fleet-map__readout" aria-live="polite">
      <template v-if="readout">
        <UiStatusDot :status="hostStatus(readout.host)" />
        <strong>{{ readout.id }}</strong>
        <span class="fleet-map__value tnum" :class="tileClass(readout)">
          {{ LABELS[metric] }} {{ valueText(readout) }}
        </span>
        <span class="fleet-map__meta">
          {{ readout.project.name }} · {{ readout.host.os }} · {{ readout.host.cores }} vCPU
          <template v-if="readout.alerts"> · {{ t('hosts.alerts', readout.alerts) }}</template>
        </span>
        <span v-if="!hovered" class="fleet-map__hint">{{ t('hosts.map.hint') }}</span>
      </template>
    </div>

    <section v-for="g in sorted" :key="g.key" class="fleet-map__group">
      <header v-if="g.label" class="fleet-map__head">
        <UiLetterBadge :letter="g.project.letter" :tint="g.project.tint" size="xs" />
        <span>{{ g.label }}</span>
        <span class="fleet-map__count tnum">{{ g.rows.length }}</span>
      </header>
      <div class="fleet-map__tiles" @mouseleave="hovered = null">
        <RouterLink
          v-for="r in g.rows"
          :key="r.id"
          :to="`/hosts/${r.id}`"
          class="fleet-map__tile"
          :class="[tileClass(r), { 'has-alert': r.alerts }]"
          :style="{ '--v': intensity(r) }"
          :aria-label="`${r.id}: ${LABELS[metric]} ${valueText(r)}`"
          @mouseenter="hovered = r"
          @focus="hovered = r"
          @blur="hovered = null"
        />
      </div>
    </section>

    <footer class="fleet-map__legend" aria-hidden="true">
      <span><i class="fleet-map__tile" style="--v: 10" />{{ t('hosts.map.low') }}</span>
      <span><i class="fleet-map__tile" style="--v: 65" />{{ t('hosts.map.high') }}</span>
      <span><i class="fleet-map__tile is-warn" />{{ t('hosts.map.warn') }}</span>
      <span><i class="fleet-map__tile is-crit" />{{ t('hosts.map.crit') }}</span>
      <span><i class="fleet-map__tile is-off" />{{ t('hosts.map.off') }}</span>
      <span><i class="fleet-map__tile has-alert" style="--v: 20" />{{ t('hosts.map.alert') }}</span>
    </footer>
  </div>
</template>

<style scoped>
.fleet-map {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 16px 18px 18px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.fleet-map__readout {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  min-height: 24px;
  font-size: 13px;
}

.fleet-map__readout strong {
  font-weight: 500;
}

.fleet-map__value.is-warn {
  color: var(--status-warn);
}

.fleet-map__value.is-crit {
  color: var(--status-crit);
}

.fleet-map__meta,
.fleet-map__hint {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.fleet-map__hint {
  margin-left: auto;
  color: var(--color-ash-gray);
}

.fleet-map__group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.fleet-map__head {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 12.5px;
}

.fleet-map__count {
  color: var(--color-ash-gray);
}

.fleet-map__tiles {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.fleet-map__tile {
  position: relative;
  display: inline-block;
  width: 20px;
  height: 20px;
  border-radius: 5px;
  /* Normal: from light gray to dark gray by the metric value */
  background: color-mix(in oklab, var(--color-slate-gray) calc(var(--v, 0) * 0.9%), #e2e2e5);
  transition: transform 0.15s var(--ease-out), box-shadow 0.15s;
}

a.fleet-map__tile:hover,
a.fleet-map__tile:focus-visible {
  z-index: 1;
  transform: scale(1.25);
  box-shadow: 0 0 0 2px var(--color-paper-white), 0 0 0 3.5px var(--color-ink-black);
  outline: none;
}

.fleet-map__tile.is-warn {
  background: var(--status-warn);
}

.fleet-map__tile.is-crit {
  background: var(--status-crit);
}

.fleet-map__tile.is-off {
  background: repeating-linear-gradient(135deg, #d9d9dc 0 3px, #ececee 3px 6px);
}

/* An alert is a dot in the corner, so as not to compete with the metric color */
.fleet-map__tile.has-alert::after {
  content: '';
  position: absolute;
  top: -2px;
  right: -2px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--status-crit);
  box-shadow: 0 0 0 1.5px var(--surface-card-mist);
}

.fleet-map__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.fleet-map__legend span {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.fleet-map__legend .fleet-map__tile {
  width: 12px;
  height: 12px;
  border-radius: 3px;
}

.fleet-map__legend .fleet-map__tile.has-alert::after {
  width: 5px;
  height: 5px;
}
</style>
