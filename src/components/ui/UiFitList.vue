<script setup>
import { computed, ref } from 'vue'
import { useElementSize } from '@/composables/useElementSize'

// A list that takes the height of its neighbours and shows as many rows as fit in it.
// It does not stretch the page itself: it asks for room only for the first min rows. The parent is a flex column.
const props = defineProps({
  items: { type: Array, required: true },
  row: { type: Number, required: true }, // row height, px
  min: { type: Number, default: 3 },
  max: { type: Number, default: 14 },
  least: { type: Number, default: 0 }, // if fewer fit, show nothing
})
const el = ref(null)
const { height } = useElementSize(el)
const base = computed(() => Math.min(props.items.length, props.min))
const shown = computed(() => {
  const n = Math.min(props.max, props.items.length, Math.max(base.value, Math.floor((height.value + 1) / props.row)))
  return n < props.least ? 0 : n
})
</script>

<template>
  <ul ref="el" class="fit" :style="{ minHeight: `${base * row}px`, '--fit-row': `${row}px` }">
    <li v-for="(item, i) in items.slice(0, shown)" :key="item.id ?? i"><slot :item="item" /></li>
  </ul>
</template>

<style scoped>
.fit {
  flex: 1 1 0;
  overflow: hidden;
}

.fit li {
  height: var(--fit-row);
}
</style>
