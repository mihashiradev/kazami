<script setup>
import { computed } from 'vue'
import { metricOf, useFleetState } from '@/composables/useFleetState'
import { metricValue } from '@/lib/format'
import { levelOf, limitsFor, metricInfo } from '@/lib/metrics'
import { t } from '@/i18n'

// Fleet resources: for each reading, the most loaded host and a bar up to the threshold.
// Below, who else is over the threshold. It is clear at once where we will hit limits first.
const { online } = useFleetState()

const ROWS = [
  { key: 'cpu' },
  { key: 'mem' },
  { key: 'disk' },
  { key: 'load' },
]

const rows = computed(() => {
  return ROWS.map((r) => {
    const m = metricInfo(r.key)
    // Load avg is compared as a percentage of cores: 4 on 16 cores and 4 on 2 are different stories
    const hosts = online.value
      .filter((row) => metricOf(row, r.key) != null)
      .map(({ host: h, [r.key]: v }) => {
        const lim = limitsFor(m, h)
        const pct = r.key === 'load' ? (v / h.cores) * 100 : v
        return { h, v, pct, level: levelOf(v, m, h), warnPct: r.key === 'load' ? 75 : lim?.warn }
      })
      .sort((a, b) => b.pct - a.pct)
    const top = hosts[0]
    const over = hosts.filter((x) => x.level !== 'ok')
    return { ...r, label: m.label, m, top, others: over.filter((x) => x !== top) }
  }).filter((r) => r.top)
})

const shown = (r, x) => (r.key === 'load' ? t('overview.simple.res.loadOnCores', { value: metricValue(x.v, r.m), n: x.h.cores }, x.h.cores) : `${metricValue(x.v, r.m)}%`)
</script>

<template>
  <p v-if="!rows.length" class="res__none">{{ t('overview.simple.resources.none') }}</p>
  <ul v-else class="res">
    <li v-for="r in rows" :key="r.key" class="res__row">
      <div class="res__head">
        <span class="res__label">{{ r.label }}</span>
        <RouterLink :to="`/hosts/${r.top.h.id}`" class="res__top">
          {{ r.top.h.id }}
          <b class="tnum" :class="`is-${r.top.level}`">{{ shown(r, r.top) }}</b>
        </RouterLink>
      </div>
      <div class="res__bar" :class="`is-${r.top.level}`">
        <span class="res__fill" :style="{ width: `${Math.min(100, r.top.pct)}%` }" />
        <span v-if="r.top.warnPct" class="res__mark" :style="{ left: `${r.top.warnPct}%` }" :title="t('overview.simple.res.warnMark')" />
      </div>
      <p class="res__note">
        <template v-if="r.others.length">
          {{ t('overview.simple.res.alsoOver') }}
          <template v-for="(x, i) in r.others.slice(0, 3)" :key="x.h.id">{{ i ? ', ' : ' ' }}<RouterLink :to="`/hosts/${x.h.id}`">{{ x.h.id }}</RouterLink></template>
          <template v-if="r.others.length > 3"> {{ t('overview.simple.res.andMore', { n: r.others.length - 3 }) }}</template>
        </template>
        <template v-else-if="r.top.level !== 'ok'">{{ t('overview.simple.res.othersOk') }}</template>
        <template v-else>{{ t('overview.simple.res.allOk') }}</template>
      </p>
    </li>
  </ul>
</template>

<style scoped>
.res {
  display: flex;
  flex: 1;
  flex-direction: column;
  justify-content: space-between;
  gap: 16px;
}

.res__row {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.res__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}

.res__label {
  font-size: 14px;
  font-weight: 500;
}

.res__top {
  display: inline-flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.res__top:hover {
  color: var(--color-ink-black);
}

.res__top b {
  font-size: 14px;
  font-weight: 500;
  color: var(--color-ink-black);
}

.res__top b.is-warn {
  color: var(--warn-mid);
}

.res__top b.is-crit {
  color: var(--crit-text);
}

.res__bar {
  position: relative;
  height: 8px;
  border-radius: 4px;
  background: var(--line);
}

.res__fill {
  position: absolute;
  inset: 0 auto 0 0;
  border-radius: 4px;
  background: var(--status-ok);
  transition: width 0.6s var(--ease-out);
}

.res__bar.is-warn .res__fill {
  background: var(--status-warn);
}

.res__bar.is-crit .res__fill {
  background: var(--status-crit);
}

.res__mark {
  position: absolute;
  top: -3px;
  bottom: -3px;
  width: 2px;
  margin-left: -1px;
  border-radius: 1px;
  background: var(--color-ink-black);
  opacity: 0.35;
}

.res__note {
  font-size: 12.5px;
  color: var(--color-ash-gray);
}

.res__note a {
  color: var(--color-slate-gray);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.res__note a:hover {
  color: var(--color-ink-black);
}

.res__none {
  font-size: 13px;
  color: var(--color-smoke-gray);
}
</style>
