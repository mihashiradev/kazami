<script setup>
import { computed, ref } from 'vue'
import { useElementSize } from '@/composables/useElementSize'
import { gridFit } from '@/lib/gridFit'

// A card grid without empty places: the number of columns fits the number of cards, and the rest
// of the last row is taken by tail, "add more". If the last row is full, no tail is needed
const props = defineProps({
  count: { type: Number, required: true },
  min: { type: Number, default: 260 }, // the narrowest card, px
  gap: { type: Number, default: 12 },
  lead: { type: Boolean, default: false }, // the first card is wider if the row is not full
  max: { type: Number, default: 1.7 }, // how many times wider than min a card can be
})
const slots = defineSlots()
const el = ref(null)
const { width } = useElementSize(el)
const fit = computed(() => gridFit({ width: width.value, count: props.count, min: props.min, gap: props.gap, tail: !!slots.tail, max: props.max }))
const columns = computed(() => (fit.value ? `repeat(${fit.value.cols}, minmax(0, 1fr))` : `repeat(auto-fill, minmax(min(${props.min}px, 100%), 1fr))`))
</script>

<template>
  <TransitionGroup ref="el" tag="div" name="card-grid" class="card-grid" :class="{ 'has-lead': lead && fit?.free }" :style="{ gridTemplateColumns: columns, gap: `${gap}px`, '--lead': (fit?.free ?? 0) + 1 }">
    <slot />
    <div v-if="$slots.tail && fit?.free" key="tail" class="card-grid__tail" :style="{ gridColumn: `span ${fit.free}` }"><slot name="tail" /></div>
  </TransitionGroup>
</template>

<style scoped>
.card-grid {
  position: relative;
  display: grid;
}

.card-grid.has-lead :deep(> :first-child) {
  grid-column: span var(--lead);
}

.card-grid__tail {
  display: grid;
  min-width: 0;
}

.card-grid-move {
  transition: transform 0.4s var(--ease-out);
}

.card-grid-enter-active {
  transition: opacity 0.3s ease, transform 0.35s var(--ease-out);
}

.card-grid-leave-active {
  transition: opacity 0.14s ease, transform 0.14s ease;
}

.card-grid-enter-from,
.card-grid-leave-to {
  opacity: 0;
  transform: scale(0.97);
}
</style>
