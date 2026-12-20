<script setup>
// noteTone: muted | warn | crit
defineProps({
  label: { type: String, default: '' },
  value: { type: [String, Number], default: '' },
  of: { type: [String, Number], default: null },
  unit: { type: String, default: '' },
  note: { type: String, default: '' },
  noteTone: { type: String, default: 'muted' },
  size: { type: String, default: 'md' },
})
</script>

<template>
  <div class="ui-stat" :class="`ui-stat--${size}`">
    <span v-if="label || $slots.label" class="ui-stat__label"><slot name="label">{{ label }}</slot></span>
    <span class="ui-stat__value tnum">
      {{ value }}<span v-if="of != null" class="ui-stat__of"> / {{ of }}</span><span v-if="unit" class="ui-stat__of ui-stat__unit">{{ unit }}</span>
    </span>
    <span v-if="note" class="ui-stat__note" :class="`is-${noteTone}`">{{ note }}</span>
  </div>
</template>

<style scoped>
.ui-stat {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.ui-stat__label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--t-mid, var(--color-slate-gray));
}

.ui-stat__value {
  font-size: 22px;
  font-weight: 500;
  letter-spacing: -0.4px;
  line-height: 1.2;
  white-space: nowrap;
}

.ui-stat--lg .ui-stat__value {
  font-size: 30px;
  letter-spacing: -0.6px;
}

.ui-stat__of {
  font-size: 15px;
  font-weight: 400;
  letter-spacing: 0;
  color: var(--t-mid, var(--color-ash-gray));
}

.ui-stat__unit {
  margin-left: 6px;
}

.ui-stat__note {
  font-size: 12.5px;
  color: var(--t-mid, var(--color-ash-gray));
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-stat__note.is-warn { color: var(--status-warn); }
.ui-stat__note.is-crit { color: var(--status-crit); }
</style>
