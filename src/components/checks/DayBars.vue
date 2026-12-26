<script setup>
// Daily uptime as bars: old on the left, today on the right. Every day is visible, even with no checks yet
defineProps({
  cells: { type: Array, required: true }, // [{ day, tone, title }] from dayCells
  height: { type: Number, default: 22 },
  label: { type: String, default: '' },
})
</script>

<template>
  <span class="dbars" role="img" :aria-label="label" :style="{ height: `${height}px` }">
    <i v-for="c in cells" :key="c.day" :class="`is-${c.tone}`" :title="c.title" />
  </span>
</template>

<style scoped>
.dbars {
  display: flex;
  gap: clamp(1px, 0.25cqi, 3px);
  min-width: 0;
}

.dbars i {
  flex: 1 1 0;
  min-width: 1px;
  border-radius: 2px;
  background: var(--line-strong);
}

.dbars i:hover {
  opacity: 0.7;
}

.dbars .is-ok {
  background: var(--status-ok);
}

.dbars .is-warn {
  background: var(--status-warn);
}

.dbars .is-crit {
  background: var(--status-crit);
}
</style>
