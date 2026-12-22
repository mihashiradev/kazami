<script setup>
import { computed } from 'vue'
import { num } from '@/lib/format'

const props = defineProps({
  value: { type: Number, default: null },
  label: { type: String, default: '' },
  max: { type: Number, default: 100 },
  warn: { type: Number, default: 75 },
  crit: { type: Number, default: 90 },
  unit: { type: String, default: '%' },
  showValue: { type: Boolean, default: true },
})

const pct = computed(() => Math.min(100, Math.max(0, ((props.value ?? 0) / props.max) * 100)))
const level = computed(() => {
  if (props.value == null) return ''
  if (props.value >= props.crit) return 'is-crit'
  if (props.value >= props.warn) return 'is-warn'
  return ''
})
</script>

<template>
  <div class="ui-meter" :class="[level, { 'has-label': label }]">
    <span v-if="label" class="ui-meter__label">{{ label }}</span>
    <span class="ui-meter__track"><span class="ui-meter__fill" :style="{ width: `${pct}%` }" /></span>
    <span v-if="showValue" class="ui-meter__value tnum">{{ num(value) }}{{ unit }}</span>
  </div>
</template>

<style scoped>
.ui-meter {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 36px;
  align-items: center;
  gap: 8px;
  font-size: 11.5px;
}

.ui-meter.has-label {
  grid-template-columns: 32px minmax(0, 1fr) 36px;
}

.ui-meter__label {
  color: var(--t-mid, var(--color-slate-gray));
}

.ui-meter__track {
  height: 4px;
  border-radius: 9999px;
  background: var(--t-line, var(--line));
  overflow: hidden;
}

.ui-meter__fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--t-accent, var(--color-ink-black));
  transition: width 0.6s var(--ease-out);
}

.ui-meter__value {
  text-align: right;
}

.is-warn .ui-meter__fill { background: var(--status-warn); }
.is-crit .ui-meter__fill { background: var(--status-crit); }
.is-crit .ui-meter__value { color: var(--status-crit); font-weight: 500; }
</style>
