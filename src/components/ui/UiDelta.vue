<script setup>
import { ArrowUp, ArrowDown } from 'lucide-vue-next'
import { num } from '@/lib/format'

defineProps({
  value: { type: Number, default: null },
  suffix: { type: String, default: '%' },
  decimals: { type: Number, default: 1 },
  note: { type: String, default: '' },
})
</script>

<template>
  <span v-if="value != null && Number.isFinite(value)" class="ui-delta tnum">
    <component :is="value >= 0 ? ArrowUp : ArrowDown" class="ui-delta__icon" />
    {{ num(Math.abs(value), decimals) }}{{ suffix }}
    <span v-if="note" class="ui-delta__note">{{ note }}</span>
  </span>
</template>

<style scoped>
.ui-delta {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 12.5px;
  font-weight: 500;
  white-space: nowrap;
  color: var(--t-ink, var(--color-ink-black));
}

.ui-delta__icon {
  width: 13px;
  height: 13px;
  stroke-width: 2.25;
}

.ui-delta__note {
  margin-left: 2px;
  font-weight: 400;
  color: var(--t-mid, var(--color-slate-gray));
}
</style>
