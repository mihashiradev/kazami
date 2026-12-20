<script setup>
// A setting row: label and explanation on the left, the control on the right.
// On narrow widths the control moves below the label.
defineProps({
  label: { type: String, required: true },
  hint: { type: String, default: '' },
  wide: { type: Boolean, default: false }, // a wide control (field, list)
})
</script>

<template>
  <div class="srow" :class="{ 'is-wide': wide }">
    <div class="srow__text">
      <span class="srow__label">{{ label }}</span>
      <small v-if="hint || $slots.hint" class="srow__hint"><slot name="hint">{{ hint }}</slot></small>
    </div>
    <div class="srow__control"><slot /></div>
  </div>
</template>

<style scoped>
.srow {
  container-type: inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px 24px;
  padding: 12px 0;
}

.srow + .srow {
  border-top: 1px solid var(--border-hairline);
}

.srow.is-wide {
  grid-template-columns: minmax(180px, 0.8fr) minmax(0, 1.2fr);
}

.srow__text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.srow__label {
  font-size: 13.5px;
  color: var(--color-ink-black);
}

.srow__hint {
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.srow__control {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  min-width: 0;
}

.srow.is-wide .srow__control {
  justify-content: stretch;
}

.srow.is-wide .srow__control > * {
  flex: 1 1 auto;
}

@container (max-width: 520px) {
  .srow,
  .srow.is-wide {
    grid-template-columns: minmax(0, 1fr);
  }

  .srow__control {
    justify-content: flex-start;
  }
}
</style>
