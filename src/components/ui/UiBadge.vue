<script setup>
// A short status in a pill. tone: ok | warn | crit | muted
defineProps({ tone: { type: String, default: 'muted' } })
</script>

<template>
  <span class="ui-badge" :class="`is-${tone}`"><slot /></span>
</template>

<style scoped>
.ui-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 1px 7px;
  border-radius: 9999px;
  font-size: 11px;
  line-height: 16px;
  white-space: nowrap;
}

.is-ok {
  background: rgb(63 154 98 / 0.12);
  color: #2c6a3e;
}

.is-warn {
  background: rgb(212 137 42 / 0.15);
  color: #94601c;
}

.is-crit {
  background: rgb(204 74 54 / 0.12);
  color: #a63a29;
}

.is-muted {
  background: rgb(0 0 0 / 0.06);
  color: var(--color-slate-gray);
}
</style>
