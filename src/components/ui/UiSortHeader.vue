<script setup>
import { computed } from 'vue'
import { ArrowDown, ArrowUp } from 'lucide-vue-next'

// A sortable column header. Click: first direction → reverse → reset
// to the default sort (fallback). Numbers sort in descending order first,
// text alphabetically.
const sort = defineModel({ type: Object, required: true })
const props = defineProps({
  column: { type: String, required: true },
  label: { type: String, required: true },
  first: { type: String, default: 'desc' },
  fallback: { type: Object, default: () => ({ key: 'attention', dir: 'desc' }) },
  align: { type: String, default: 'start' },
})

const active = computed(() => sort.value.key === props.column)
const ariaSort = computed(() => (active.value ? (sort.value.dir === 'asc' ? 'ascending' : 'descending') : 'none'))

function toggle() {
  if (!active.value) sort.value = { key: props.column, dir: props.first }
  else if (sort.value.dir === props.first) sort.value = { key: props.column, dir: props.first === 'desc' ? 'asc' : 'desc' }
  else sort.value = { ...props.fallback }
}
</script>

<template>
  <span class="sort-h" :class="[`is-${align}`, { 'is-active': active }]" role="columnheader" :aria-sort="ariaSort">
    <button type="button" @click="toggle">
      <span>{{ label }}</span>
      <ArrowUp v-if="active && sort.dir === 'asc'" :size="12" aria-hidden="true" />
      <ArrowDown v-else-if="active" :size="12" aria-hidden="true" />
    </button>
  </span>
</template>

<style scoped>
.sort-h {
  display: flex;
  min-width: 0;
}

.sort-h.is-end {
  justify-content: flex-end;
}

.sort-h button {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  max-width: 100%;
  margin: 0 -4px;
  padding: 2px 4px;
  border-radius: 6px;
  font: inherit;
  color: inherit;
  white-space: nowrap;
  transition: color 0.15s, background 0.15s;
}

.sort-h button span {
  overflow: hidden;
  text-overflow: ellipsis;
}

.sort-h button:hover {
  color: var(--color-ink-black);
  background: rgb(var(--tone) / 0.04);
}

.sort-h.is-active button {
  color: var(--color-ink-black);
}
</style>
