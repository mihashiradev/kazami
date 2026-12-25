<script setup>
import { Plus } from 'lucide-vue-next'

// The last cell of the card grid: add one more
defineProps({ title: { type: String, required: true }, text: { type: String, default: '' } })
defineEmits(['add'])
</script>

<template>
  <button type="button" class="add-tile" @click="$emit('add')">
    <span class="add-tile__icon"><Plus :size="17" /></span>
    <b>{{ title }}</b>
    <small v-if="text">{{ text }}</small>
  </button>
</template>

<style scoped>
.add-tile {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-width: 0;
  min-height: 120px;
  padding: 18px;
  border: 1.5px dashed var(--color-smoke-gray);
  border-radius: var(--radius-card);
  text-align: center;
  color: var(--color-slate-gray);
  transition: border-color 0.15s, background 0.15s, color 0.15s;
}

.add-tile:hover {
  border-color: var(--color-ash-gray);
  color: var(--color-ink-black);
  background: var(--surface-card-mist);
}

.add-tile__icon {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  margin-bottom: 4px;
  border-radius: 11px;
  background: var(--surface-card-mist);
}

.add-tile:hover .add-tile__icon {
  background: var(--color-paper-white);
}

.add-tile b {
  font-size: 13.5px;
  font-weight: 500;
}

.add-tile small {
  max-width: 420px;
  font-size: 12.5px;
  line-height: 1.45;
  text-wrap: balance;
}
</style>
