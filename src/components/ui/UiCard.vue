<script setup>
// The base surface. variant: mist | float | tint | peach
defineProps({
  as: { type: [String, Object], default: 'section' },
  variant: { type: String, default: 'mist' },
  tint: { type: String, default: null },
  pad: { type: String, default: 'md' },
})
</script>

<template>
  <component
    :is="as"
    class="ui-card"
    :class="[`ui-card--${variant}`, `ui-card--pad-${pad}`, tint && `tint-${tint}`]"
  >
    <slot />
  </component>
</template>

<style scoped>
.ui-card {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  border-radius: var(--radius-card);
}

.ui-card--pad-sm { padding: 14px; }
.ui-card--pad-md { padding: var(--card-padding); }

.ui-card--mist {
  background: var(--surface-card-mist);
  --t-line: var(--line);
}

.ui-card--float {
  background: var(--surface-elevated-white);
  box-shadow: var(--shadow-float);
  border-radius: var(--radius-elevatedcards);
}

.ui-card--tint {
  background: var(--t-bg);
  color: var(--t-ink);
}

.ui-card--peach {
  --t-ink: var(--peach-ink);
  --t-mid: var(--peach-mid);
  --t-line: var(--peach-line);
  --t-accent: var(--peach-ink);
  background: var(--peach-bg);
  color: var(--peach-ink);
}

@media (max-width: 639.98px) {
  .ui-card--pad-md { padding: 16px; }
}
</style>
