<script setup>
import { ref, onMounted, onBeforeUnmount } from 'vue'

// Smoothly changes the height to fit the content, for example when new data
// gives a block more or fewer rows.
const inner = ref(null)
const height = ref(null)
let observer

onMounted(() => {
  observer = new ResizeObserver(([entry]) => {
    height.value = entry.borderBoxSize?.[0]?.blockSize ?? entry.target.offsetHeight
  })
  observer.observe(inner.value)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <div class="ui-auto-height" :style="height == null ? null : { height: `${height}px` }">
    <div ref="inner"><slot /></div>
  </div>
</template>

<style scoped>
.ui-auto-height {
  transition: height 0.4s var(--ease-out);
  overflow: clip;
  overflow-clip-margin: 6px;
}
</style>
