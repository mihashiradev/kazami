<script setup>
import { computed } from 'vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { fleet, hostStatus, projectById } from '@/lib/fleet'
import { metricValue } from '@/lib/format'
import { levelOf } from '@/lib/metrics'
import { t } from '@/i18n'

// Hosts in one table: on top those that need attention, then the most loaded.
// The color of a number is the level against the threshold; the columns are the same for all hosts.
const props = defineProps({ limit: { type: Number, default: 8 } })
const tm = useTelemetry()
const COLS = ['cpu', 'mem', 'disk', 'load']
const RANK = { crit: 3, warn: 2, ok: 0 }

const ctrIssues = new Map()
for (const c of fleet.containerIssues) if (c.kind !== 'silent') ctrIssues.set(c.host, (ctrIssues.get(c.host) ?? 0) + 1)

const rows = computed(() => {
  void tm.state.updatedAt
  return tm.HOSTS.map((h) => {
    const cells = COLS.map((key) => {
      const m = tm.METRICS.find((x) => x.key === key)
      const v = h.online ? tm.hostValue(h.id, key) : null
      return { key, m, v, level: h.online ? levelOf(v, m, h) : 'ok' }
    })
    const status = hostStatus(h)
    const worst = Math.max(...cells.map((c) => RANK[c.level]))
    // How close a host is to its limit: the maximum of CPU, memory, disk and load per core
    const util = h.online ? Math.max(cells[0].v, cells[1].v, cells[2].v, (cells[3].v / h.cores) * 100) : 0
    const score = (status === 'off' ? 1000 : 0) + (status === 'crit' ? 500 : 0) + (ctrIssues.has(h.id) ? 200 : 0) + worst * 100 + util
    return { h, cells, status, ctr: ctrIssues.get(h.id) ?? 0, score, project: projectById(h.project) }
  }).sort((a, b) => b.score - a.score)
})
const shown = computed(() => rows.value.slice(0, props.limit))
const rest = computed(() => rows.value.length - shown.value.length)
</script>

<template>
  <div class="ht" role="table" :aria-label="t('overview.simple.table.aria')">
    <div class="ht__row ht__head" role="row">
      <span role="columnheader">{{ t('overview.simple.table.host') }}</span>
      <span role="columnheader" class="c-num">CPU</span>
      <span role="columnheader" class="c-num">{{ t('mock.metric.mem') }}</span>
      <span role="columnheader" class="c-num">{{ t('mock.metric.disk') }}</span>
      <span role="columnheader" class="c-num c-load">Load</span>
      <span role="columnheader" class="c-num c-ctr" :data-short="t('overview.simple.table.containersShort')">{{ t('overview.simple.table.containers') }}</span>
    </div>
    <RouterLink v-for="r in shown" :key="r.h.id" :to="`/hosts/${r.h.id}`" class="ht__row" role="row">
      <span class="c-host" role="cell">
        <UiStatusDot :status="r.status" />
        <b>{{ r.h.id }}</b>
        <UiLetterBadge v-if="r.project" :letter="r.project.letter" :tint="r.project.tint" size="xs" :title="r.project.name" />
      </span>
      <template v-if="r.h.online">
        <span
          v-for="c in r.cells"
          :key="c.key"
          role="cell"
          class="c-num tnum"
          :class="[`is-${c.level}`, { 'c-load': c.key === 'load' }]"
          :title="c.key === 'load' ? t('overview.simple.table.cores', r.h.cores) : undefined"
        >
          {{ metricValue(c.v, c.m) }}<small v-if="c.key !== 'load'">%</small>
        </span>
      </template>
      <span v-else role="cell" class="c-off">{{ t('overview.simple.table.offline', { min: r.h.silentMin }) }}</span>
      <span role="cell" class="c-num c-ctr tnum" :class="{ 'is-warn': r.ctr }">
        {{ r.h.containers.running }}<small>/{{ r.h.containers.total }}</small>
        <em v-if="r.ctr">{{ t('overview.simple.table.ctrIssues', r.ctr) }}</em>
      </span>
    </RouterLink>
    <RouterLink v-if="rest" to="/hosts" class="ht__more">{{ t('overview.simple.table.more', rest) }}</RouterLink>
  </div>
</template>

<style scoped>
.ht {
  display: flex;
  flex-direction: column;
  container-type: inline-size;
}

.ht__row {
  display: grid;
  grid-template-columns: minmax(120px, 1.6fr) repeat(4, minmax(52px, 0.7fr)) minmax(90px, 1fr);
  align-items: center;
  gap: 8px;
  min-height: 38px;
  padding: 0 8px;
  border-radius: 8px;
  font-size: 13.5px;
}

a.ht__row:hover {
  background: var(--hover-bg);
}

a.ht__row + a.ht__row {
  box-shadow: 0 -1px 0 #e3e3e6;
}

a.ht__row:hover,
a.ht__row:hover + a.ht__row {
  box-shadow: none;
}

.ht__head {
  min-height: 28px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.c-host {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.c-host b {
  overflow: hidden;
  font-weight: 500;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.c-num {
  text-align: right;
}

.c-num small {
  font-size: 11px;
  color: var(--color-ash-gray);
}

.c-num.is-warn {
  color: #a8691a;
}

.c-num.is-crit {
  font-weight: 500;
  color: #a63a29;
}

.c-ctr em {
  display: block;
  font-size: 11.5px;
  font-style: normal;
  line-height: 1.2;
}

.c-off {
  grid-column: 2 / span 4;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.ht__more {
  align-self: flex-start;
  margin: 8px 8px 0;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.ht__more:hover {
  color: var(--color-ink-black);
}

@container (max-width: 520px) {
  .ht__row {
    grid-template-columns: minmax(0, 1.5fr) repeat(3, minmax(44px, 0.7fr)) minmax(54px, 0.8fr);
    gap: 6px;
    padding: 0 4px;
    font-size: 13px;
  }
  .c-load {
    display: none;
  }
  .c-off {
    grid-column: 2 / span 3;
  }
  .ht__head .c-ctr {
    font-size: 0;
  }
  .ht__head .c-ctr::after {
    content: attr(data-short);
    font-size: 12px;
  }
}
</style>
