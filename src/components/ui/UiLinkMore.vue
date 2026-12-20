<script setup>
defineProps({ to: { type: [String, Object], required: true } })
</script>

<template>
  <RouterLink :to="to" class="ui-more">
    <slot />
    <span class="ui-more__arrow" aria-hidden="true">→</span>
  </RouterLink>
</template>

<style scoped>
.ui-more {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12.5px;
  color: var(--t-mid, var(--color-slate-gray));
  transition: color 0.15s;
}

.ui-more__arrow {
  transition: transform 0.2s var(--ease-out);
}

.ui-more:hover {
  color: var(--t-ink, var(--color-ink-black));
}

.ui-more:hover .ui-more__arrow {
  transform: translateX(2px);
}
</style>
