<script setup>
import { computed } from 'vue'
import { monotonePath, runs } from '@/lib/chart'

// Mini trend chart for list rows.
const props = defineProps({
  values: { type: Array, required: true },
  width: { type: Number, default: 64 },
  height: { type: Number, default: 22 },
  domain: { type: Array, default: null },
})

const PAD = 2.5

const path = computed(() => {
  const v = props.values
  const vals = v.filter((x) => x != null)
  if (vals.length < 2) return { line: '', last: null }
  const [lo, hi] = props.domain ?? [Math.min(...vals), Math.max(...vals)]
  const span = hi - lo || 1
  const pts = v.map((val, i) =>
    val == null
      ? null
      : [PAD + (i / (v.length - 1)) * (props.width - PAD * 2), PAD + (1 - (val - lo) / span) * (props.height - PAD * 2)],
  )
  return { line: runs(pts).map(monotonePath).join(' '), last: pts.findLast((p) => p) }
})
</script>

<template>
  <svg class="sparkline" :width="width" :height="height" :viewBox="`0 0 ${width} ${height}`" aria-hidden="true">
    <path :d="path.line" class="sparkline__line" />
    <circle v-if="path.last" :cx="path.last[0]" :cy="path.last[1]" r="2" class="sparkline__dot" />
  </svg>
</template>

<style scoped>
.sparkline {
  display: block;
  flex: none;
  overflow: visible;
  color: var(--spark-color, currentColor);
}

.sparkline__line {
  fill: none;
  stroke: currentColor;
  stroke-width: 1.5;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.sparkline__dot {
  fill: currentColor;
}
</style>
