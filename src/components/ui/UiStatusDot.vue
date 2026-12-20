<script setup>
// status: ok | warn | crit | off
defineProps({
  status: { type: String, default: 'ok' },
  label: { type: String, default: '' },
})
</script>

<template>
  <span
    class="ui-dot"
    :class="`is-${status}`"
    :role="label ? 'img' : undefined"
    :aria-label="label || undefined"
    :aria-hidden="label ? undefined : 'true'"
    :title="label || undefined"
  />
</template>

<style scoped>
.ui-dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex: none;
  background: var(--status-ok);
}

.is-warn { background: var(--status-warn); }
.is-crit { background: var(--status-crit); }
.is-off { background: var(--status-off); }
</style>
