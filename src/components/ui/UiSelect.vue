<script setup>
import { ChevronDown } from 'lucide-vue-next'

// A dropdown on a native select: works from the keyboard and on a phone.
// options — [{ value, label, disabled }] or strings.
const model = defineModel({ type: [String, Number, Boolean, null], default: null })
defineProps({
  options: { type: Array, required: true },
  size: { type: String, default: 'md' },
  disabled: { type: Boolean, default: false },
})
const val = (o) => (typeof o === 'object' ? o.value : o)
const lab = (o) => (typeof o === 'object' ? o.label : o)
</script>

<template>
  <span class="ui-select" :class="`ui-select--${size}`">
    <select v-model="model" :disabled="disabled">
      <option v-for="o in options" :key="String(val(o))" :value="val(o)" :disabled="!!o?.disabled">{{ lab(o) }}</option>
    </select>
    <ChevronDown :size="14" aria-hidden="true" />
  </span>
</template>

<style scoped>
.ui-select:has(select:disabled) {
  opacity: 0.5;
}

.ui-select {
  position: relative;
  display: inline-flex;
  min-width: 0;
}

select {
  width: 100%;
  height: 34px;
  padding: 0 30px 0 12px;
  border: 0;
  border-radius: 10px;
  outline: none;
  font: inherit;
  font-size: 13px;
  color: var(--color-ink-black);
  background: var(--surface-card-mist);
  appearance: none;
  cursor: pointer;
  transition: box-shadow 0.15s;
}

.ui-select--sm select {
  height: 30px;
  font-size: 12.5px;
}

select:focus-visible {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.ui-select svg {
  position: absolute;
  top: 50%;
  right: 10px;
  transform: translateY(-50%);
  color: var(--color-slate-gray);
  pointer-events: none;
}
</style>
