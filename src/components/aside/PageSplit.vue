<script setup>
import { computed, ref } from 'vue'
import { useElementSize } from '@/composables/useElementSize'

// Main content on the left, details on the right; on a narrow screen the details move down.
// The width is measured by the page: its root has container-type.
// Without fill the right column sticks with the screen: next to a long left one no empty space is left under it.
// fill is for a short page: columns of equal height, the last card of each takes the remainder
defineProps({ fill: { type: Boolean, default: false } })

const TOP = 68 // under the top panel
const side = ref(null)
const { height } = useElementSize(side)
// The column is taller than the screen: it sticks by its bottom edge, otherwise its end cannot be read
const top = computed(() => (height.value ? `min(${TOP}px, calc(100vh - ${Math.ceil(height.value) + 16}px))` : `${TOP}px`))
</script>

<template>
  <div class="split" :class="{ 'is-fill': fill }">
    <div class="split__main"><slot /></div>
    <aside ref="side" class="split__side" :style="{ '--side-top': top }"><slot name="side" /></aside>
  </div>
</template>

<style scoped>
.split {
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(320px, 22cqi, 400px);
  gap: 12px;
  align-items: start;
}

.split__main,
.split__side {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

.split__side {
  position: sticky;
  top: var(--side-top);
}

.is-fill {
  align-items: stretch;
}

.is-fill .split__side {
  position: static;
}

.is-fill .split__main > :slotted(:last-child),
.is-fill .split__side > :slotted(:last-child) {
  flex: 1 0 auto;
}

@container (max-width: 1080px) {
  .split {
    grid-template-columns: minmax(0, 1fr);
  }

  .split__side {
    position: static;
  }
}

/* Cards in pairs, an odd one takes the full width */
@container (min-width: 700px) and (max-width: 1080px) {
  .split__side {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .split__side > :slotted(:last-child:nth-child(odd)) {
    grid-column: 1 / -1;
  }
}
</style>
