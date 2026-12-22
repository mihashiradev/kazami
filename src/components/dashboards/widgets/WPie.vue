<script setup>
import { computed, ref } from 'vue'
import { fmt, reduce } from '@/lib/dashboards/widgets'
import { t } from '@/i18n'

// Donut: each series' share of the total. Over eight, the tail is folded into "other".
const props = defineProps({
  data: { type: Object, required: true },
  options: { type: Object, default: () => ({}) },
})

const hover = ref(null)
const parts = computed(() => {
  const list = props.data.series
    .map((s) => ({ id: s.id, name: s.name, color: s.color, v: Math.max(0, reduce(s.values, props.options.reducer) ?? 0) }))
    .filter((p) => p.v > 0)
    .sort((a, b) => b.v - a.v)
  const limit = Number(props.options.limit) || 8
  const head = list.slice(0, limit)
  const rest = list.slice(limit).reduce((n, p) => n + p.v, 0)
  if (rest > 0) head.push({ id: 'rest', name: t('dashboards.w.other'), color: 'var(--neutral)', v: rest })
  const total = head.reduce((n, p) => n + p.v, 0) || 1
  let acc = 0
  return head.map((p) => {
    const from = acc / total
    acc += p.v
    return { ...p, from, to: acc / total, share: (p.v / total) * 100, value: fmt(p.v, props.data.format) }
  })
})
const total = computed(() => fmt(parts.value.reduce((n, p) => n + p.v, 0), props.data.format))

const R = 36
const C = 2 * Math.PI * R
</script>

<template>
  <div class="wpie">
    <svg viewBox="0 0 100 100" class="wpie__ring" aria-hidden="true">
      <circle cx="50" cy="50" :r="R" class="wpie__track" />
      <circle
        v-for="p in parts"
        :key="p.id"
        cx="50"
        cy="50"
        :r="R"
        class="wpie__seg"
        :class="{ 'is-dim': hover && hover !== p.id }"
        :stroke="p.color"
        :stroke-dasharray="`${Math.max(0, (p.to - p.from) * C - 0.8)} ${C}`"
        :stroke-dashoffset="-p.from * C"
        transform="rotate(-90 50 50)"
      />
      <text x="50" y="50" class="wpie__total tnum">{{ hover ? parts.find((p) => p.id === hover)?.value : total }}</text>
      <text x="50" y="60" class="wpie__unit">{{ hover ? `${fmt(parts.find((p) => p.id === hover)?.share, { decimals: 1 })} %` : data.format.suffix || t('dashboards.w.total') }}</text>
    </svg>
    <ul class="wpie__legend">
      <li v-for="p in parts" :key="p.id" @mouseenter="hover = p.id" @mouseleave="hover = null">
        <i :style="{ background: p.color }" />
        <span :title="p.name">{{ p.name }}</span>
        <b class="tnum">{{ fmt(p.share, { decimals: 0 }) }} %</b>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.wpie {
  container-type: inline-size;
  display: flex;
  align-items: center;
  gap: 16px;
  height: 100%;
  min-height: 0;
}

.wpie__ring {
  flex: none;
  height: 100%;
  max-height: 100%;
  aspect-ratio: 1;
  max-width: 55%;
}

.wpie__track {
  fill: none;
  stroke: var(--line-soft);
  stroke-width: 14;
}

.wpie__seg {
  fill: none;
  stroke-width: 14;
  transition: opacity 0.15s;
}

.wpie__seg.is-dim {
  opacity: 0.25;
}

.wpie__total {
  font-size: 12px;
  font-weight: 600;
  text-anchor: middle;
  fill: var(--color-ink-black);
}

.wpie__unit {
  font-size: 7px;
  text-anchor: middle;
  fill: var(--color-slate-gray);
}

.wpie__legend {
  flex: 1;
  min-width: 0;
  max-height: 100%;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
  font-size: 12px;
}

.wpie__legend li {
  display: flex;
  align-items: center;
  gap: 7px;
  height: 22px;
  cursor: default;
}

.wpie__legend i {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 2px;
}

.wpie__legend span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-ink-soft);
}

.wpie__legend b {
  font-weight: 500;
}

@container (max-width: 260px) {
  .wpie__legend {
    display: none;
  }

  .wpie__ring {
    max-width: 100%;
    margin: 0 auto;
  }
}
</style>
