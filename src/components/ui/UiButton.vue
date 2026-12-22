<script setup>
// variant: primary (black pill) | ghost (outline) | quiet (no background)
defineProps({
  as: { type: [String, Object], default: 'button' },
  variant: { type: String, default: 'quiet' },
  size: { type: String, default: 'md' },
  iconOnly: { type: Boolean, default: false },
})
</script>

<template>
  <component
    :is="as"
    class="ui-btn"
    :class="[`ui-btn--${variant}`, `ui-btn--${size}`, { 'ui-btn--icon': iconOnly }]"
    :type="as === 'button' ? 'button' : undefined"
  >
    <slot />
  </component>
</template>

<style scoped>
.ui-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  flex: none;
  border-radius: 9999px;
  white-space: nowrap;
  transition: background 0.15s, color 0.15s, border-color 0.15s, transform 0.15s;
}

.ui-btn:active {
  transform: scale(0.97);
}

.ui-btn--sm { height: 28px; padding: 0 10px; font-size: 13px; }
.ui-btn--md { height: 32px; padding: 0 12px; font-size: 13.5px; }
.ui-btn--lg { height: 40px; padding: 0 20px; font-size: 15px; }

.ui-btn--icon { padding: 0; aspect-ratio: 1; }

.ui-btn :deep(svg) {
  width: 16px;
  height: 16px;
  stroke-width: 1.7;
  flex: none;
}

.ui-btn--primary {
  background: var(--color-ink-black);
  color: var(--color-paper-white);
}

.ui-btn--primary:hover {
  background: var(--ink-hover);
}

.ui-btn--ghost {
  border: 1px solid var(--color-ink-black);
}

.ui-btn--ghost:hover {
  background: var(--hover-bg);
}

.ui-btn--quiet {
  color: var(--color-ink-black);
}

.ui-btn--quiet:hover {
  background: var(--hover-bg);
}

.ui-btn:disabled {
  opacity: 0.4;
  pointer-events: none;
}
</style>
