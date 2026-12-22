<script setup>
import { computed } from 'vue'
import { STATES } from '@/lib/containerRows'

// Containers by state; a click on a segment or a label filters.
// v-model is the selected state: all | problems | a key from STATES.
const props = defineProps({
  rows: { type: Array, required: true },
})
const state = defineModel({ type: String, default: 'all' })

const bar = computed(() => {
  const total = props.rows.length || 1
  return STATES.map((s) => ({ ...s, n: props.rows.filter((c) => c.stateKey === s.key).length }))
    .filter((s) => s.n)
    .map((s) => ({ ...s, pct: (s.n / total) * 100 }))
})
const toggle = (key) => (state.value = state.value === key ? 'all' : key)
</script>

<template>
  <div class="cstates">
    <div class="cstates__bar" role="img" :aria-label="bar.map((s) => `${s.label}: ${s.n}`).join(', ')">
      <button
        v-for="s in bar"
        :key="s.key"
        type="button"
        class="cstates__seg"
        :class="[`is-${s.key}`, { 'is-dim': state !== 'all' && state !== 'problems' && state !== s.key }]"
        :style="{ flexGrow: s.pct }"
        :title="`${s.label}: ${s.n}`"
        tabindex="-1"
        @click="toggle(s.key)"
      />
    </div>
    <div class="cstates__legend">
      <button
        v-for="s in bar"
        :key="s.key"
        type="button"
        class="cstates__item"
        :class="{ 'is-active': state === s.key }"
        :aria-pressed="state === s.key"
        @click="toggle(s.key)"
      >
        <i :class="`is-${s.key}`" aria-hidden="true" />
        {{ s.label }} <span class="tnum">{{ s.n }}</span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.cstates {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.cstates__bar {
  display: flex;
  gap: 3px;
  height: 8px;
}

.cstates__seg {
  flex-basis: 6px;
  min-width: 6px;
  border-radius: 9999px;
  transition: opacity 0.2s;
}

.cstates__seg.is-dim {
  opacity: 0.25;
}

.cstates__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 4px;
  margin-left: -8px;
}

.cstates__item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 26px;
  padding: 0 8px;
  border-radius: 9999px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
  transition: background 0.15s, color 0.15s;
}

.cstates__item span {
  color: var(--color-ink-black);
}

.cstates__item:hover {
  background: var(--hover-bg);
}

.cstates__item.is-active {
  color: var(--color-ink-black);
  background: var(--active-bg);
}

.cstates__item i {
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.is-ok { background: var(--status-ok); }
.is-unhealthy { background: var(--status-warn); }
.is-restarting,
.is-exited { background: var(--status-crit); }
.is-exited { opacity: 0.7; }
.is-stopped { background: var(--neutral); }
.is-silent { background: repeating-linear-gradient(135deg, var(--neutral) 0 3px, var(--line) 3px 6px); }
</style>
