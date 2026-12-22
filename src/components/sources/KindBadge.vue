<script setup>
import { computed } from 'vue'
import { KINDS } from '@/lib/sources'

// How the source is connected: OTLP, scrape, remote_write or syslog
const props = defineProps({ kind: { type: String, required: true }, transport: { type: String, default: '' } })
const info = computed(() => KINDS[props.kind] ?? KINDS.otlp)
</script>

<template>
  <span class="kind" :class="`is-${kind}`" :title="info.hint">
    {{ info.short }}<span v-if="transport" class="kind__t">{{ transport }}</span>
  </span>
</template>

<style scoped>
.kind {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 20px;
  padding: 0 7px;
  border-radius: 6px;
  font-size: 11.5px;
  font-weight: 500;
  white-space: nowrap;
  color: var(--blue-accent);
  background: rgb(47 95 166 / 0.09);
}

.kind.is-scrape,
.kind.is-remote_write {
  color: var(--orange-accent);
  background: rgb(230 82 44 / 0.1);
}

.kind.is-syslog {
  color: var(--color-ink-mid);
  background: rgb(var(--tone) / 0.06);
}

.kind__t {
  font-weight: 400;
  opacity: 0.75;
}
</style>
