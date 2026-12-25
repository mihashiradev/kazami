<script setup>
import { computed } from 'vue'
import UiFitList from '@/components/ui/UiFitList.vue'
import AlertRow from './AlertRow.vue'
import { t } from '@/i18n'

// Alerts from useFleetState: they are already ordered, from urgent to the rest
const props = defineProps({
  alerts: { type: Array, required: true },
  limit: { type: Number, default: 0 },
  fit: { type: Boolean, default: false }, // as many rows as fit next to the neighbour
  empty: { type: String, default: () => t('widgets.alerts.empty') },
})
const items = computed(() => (props.limit ? props.alerts.slice(0, props.limit) : props.alerts))
</script>

<template>
  <UiFitList v-if="fit && alerts.length" :items="alerts" :row="57" :min="3" :max="8" class="alert-list">
    <template #default="{ item }"><AlertRow :alert="item" /></template>
  </UiFitList>
  <TransitionGroup v-else-if="items.length" tag="ul" name="alert-list" class="alert-list">
    <li v-for="a in items" :key="a.id">
      <AlertRow :alert="a" />
    </li>
  </TransitionGroup>
  <p v-else class="alert-list__empty">{{ empty }}</p>
</template>

<style scoped>
.alert-list li + li {
  border-top: 1px solid var(--t-line, var(--line));
}

.alert-list-enter-active {
  transition: opacity 0.25s, transform 0.25s var(--ease-out);
}

.alert-list-enter-from {
  opacity: 0;
  transform: translateY(4px);
}

.alert-list__empty {
  padding: 12px 0;
  font-size: 13px;
  color: var(--t-mid, var(--color-slate-gray));
}
</style>
