<script setup>
import { computed, ref } from 'vue'
import { useElementSize } from '@/composables/useElementSize'
import { monotonePath, runs } from '@/lib/chart'

// A trend without axes that fills all the space given: a line in a low row, a filled chart in a tall one
const props = defineProps({
  values: { type: Array, required: true },
  domain: { type: Array, required: true }, // [min, max]
})
const el = ref(null)
const { width, height } = useElementSize(el)
const PAD = 3

const lines = computed(() => {
  const n = props.values.length
  const [lo, hi] = props.domain
  if (!width.value || n < 2) return []
  const y = (v) => PAD + (1 - Math.min(1, Math.max(0, (v - lo) / (hi - lo || 1)))) * (height.value - PAD * 2)
  const pts = props.values.map((v, i) => (v == null ? null : [PAD + (i / (n - 1)) * (width.value - PAD * 2), y(v)]))
  return runs(pts)
})
const line = computed(() => lines.value.map(monotonePath).join(' '))
const area = computed(() => lines.value.map((s) => `${monotonePath(s)} L${s.at(-1)[0]},${height.value} L${s[0][0]},${height.value} Z`).join(' '))
const last = computed(() => lines.value.at(-1)?.at(-1))
</script>

<template>
  <div ref="el" class="trend" aria-hidden="true">
    <svg v-if="line" :width="width" :height="height">
      <path :d="area" class="trend__area" />
      <path :d="line" class="trend__line" />
      <circle v-if="last" :cx="last[0]" :cy="last[1]" r="2.5" />
    </svg>
  </div>
</template>

<style scoped>
.trend {
  position: relative;
  min-width: 0;
  color: var(--trend-color, var(--color-slate-gray));
}

.trend svg {
  position: absolute;
  inset: 0;
  overflow: visible;
}

.trend__area {
  fill: currentColor;
  opacity: 0.1;
}

.trend__line {
  fill: none;
  stroke: currentColor;
  stroke-width: 1.6;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.trend circle {
  fill: currentColor;
}
</style>
