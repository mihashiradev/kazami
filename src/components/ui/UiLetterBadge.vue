<script setup>
import { computed } from 'vue'

const props = defineProps({
  name: { type: String, default: '' },
  letter: { type: String, default: '' },
  tint: { type: String, default: 'ink' },
  size: { type: String, default: 'md' },
})

const char = computed(() => (props.letter || props.name.trim()[0] || '?').toUpperCase())
</script>

<template>
  <span class="ui-badge" :class="[`tint-${tint}`, `ui-badge--${size}`]" aria-hidden="true">{{ char }}</span>
</template>

<style scoped>
.ui-badge {
  display: inline-grid;
  place-items: center;
  flex: none;
  font-weight: 500;
  line-height: 1;
  color: #fff;
  background: var(--t-badge, var(--color-ink-black));
}

.ui-badge--xs { width: 16px; height: 16px; border-radius: 4px; font-size: 10px; }
.ui-badge--sm { width: 20px; height: 20px; border-radius: 6px; font-size: 11px; }
.ui-badge--md { width: 24px; height: 24px; border-radius: 7px; font-size: 12px; }
.ui-badge--lg { width: 32px; height: 32px; border-radius: 8px; font-size: 16px; font-weight: 400; }
</style>
