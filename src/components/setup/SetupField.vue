<script setup>
// A wizard field: label, control, hint; an error slides in instead of the hint
defineProps({
  label: { type: String, required: true },
  hint: { type: String, default: '' },
  error: { type: String, default: '' },
  optional: { type: String, default: '' }, // the "optional" text
  wide: { type: Boolean, default: false }, // the full width of the grid
  tag: { type: String, default: 'label' },
})
</script>

<template>
  <component :is="tag" class="sfield" :class="{ 'is-error': error, 'is-wide': wide }">
    <span class="sfield__label">{{ label }} <em v-if="optional">{{ optional }}</em></span>
    <slot />
    <Transition name="sfield-msg" mode="out-in">
      <small v-if="error" :key="error" class="sfield__err" role="alert">{{ error }}</small>
      <small v-else-if="hint || $slots.hint" key="hint" class="sfield__hint"><slot name="hint">{{ hint }}</slot></small>
    </Transition>
  </component>
</template>

<style scoped>
.sfield {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.sfield.is-wide {
  grid-column: 1 / -1;
}

.sfield__label {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.sfield__label em {
  font-style: normal;
  color: var(--color-ash-gray);
}

.sfield :deep(.k-input) {
  height: 40px;
  font-size: 14px;
}

.sfield.is-error :deep(.k-input) {
  box-shadow: inset 0 0 0 1.5px var(--status-crit);
}

.sfield__hint,
.sfield__err {
  font-size: 12px;
  line-height: 1.45;
}

.sfield__hint {
  color: var(--color-ash-gray);
}

.sfield__err {
  color: var(--status-crit);
}

.sfield-msg-enter-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.sfield-msg-leave-active {
  transition: opacity 0.1s;
}

.sfield-msg-enter-from {
  opacity: 0;
  transform: translateY(-3px);
}

.sfield-msg-leave-to {
  opacity: 0;
}
</style>
