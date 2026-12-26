<script setup>
import { computed, reactive } from 'vue'
import { ChevronDown, ChevronRight } from 'lucide-vue-next'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiSortHeader from '@/components/ui/UiSortHeader.vue'
import Sparkline from '@/components/charts/Sparkline.vue'
import { groupSummary, level, uptimeText } from '@/lib/hostRows'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// Dense host list: one row per host, sorting by any column,
// groups with a summary. Built for hundreds of hosts: rows in a group are shown
// in portions, collapsed groups are not rendered.
const sort = defineModel('sort', { type: Object, required: true })
const props = defineProps({
  groups: { type: Array, required: true },
  // The alerts column is only where there are alerts
  alerts: { type: Boolean, default: true },
})

const summaries = computed(() => Object.fromEntries(props.groups.map((g) => [g.key, groupSummary(g.rows)])))
const PAGE = 100
const collapsed = reactive(new Set())
const shown = reactive({})

const limitOf = (key) => shown[key] ?? PAGE
const toggle = (key) => (collapsed.has(key) ? collapsed.delete(key) : collapsed.add(key))

const METRIC_COLS = [
  { key: 'cpu', label: 'CPU' },
  { key: 'mem', label: 'RAM' },
  { key: 'disk', label: t('hosts.chart.disk') },
]
const pct = (v) => (v == null ? '—' : `${num(v, 0)}%`)
</script>

<template>
  <div class="hosts-table" :class="{ 'no-alerts': !alerts }" role="table" :aria-label="t('hosts.list.title')">
    <div class="ht-row ht-head" role="row">
      <UiSortHeader v-model="sort" column="name" :label="t('hosts.table.host')" first="asc" />
      <UiSortHeader v-for="c in METRIC_COLS" :key="c.key" v-model="sort" :column="c.key" :label="c.label" align="end" />
      <UiSortHeader v-model="sort" column="load" label="Load" align="end" class="col-load" />
      <UiSortHeader v-model="sort" column="net" :label="t('hosts.chart.network')" align="end" class="col-net" />
      <UiSortHeader v-model="sort" column="containers" :label="t('hosts.table.containers')" align="end" class="col-ctr" />
      <UiSortHeader v-if="alerts" v-model="sort" column="alerts" :label="t('hosts.table.alerts')" align="end" class="col-alerts" />
      <UiSortHeader v-model="sort" column="uptime" :label="t('hosts.table.uptime')" align="end" class="col-up" />
      <span class="col-trend" role="columnheader">{{ t('hosts.card.cpuTrend') }}</span>
    </div>

    <section v-for="g in groups" :key="g.key" class="ht-group" role="rowgroup">
      <button
        v-if="g.label"
        type="button"
        class="ht-row ht-group__head"
        :aria-expanded="!collapsed.has(g.key)"
        @click="toggle(g.key)"
      >
        <template v-if="summaries[g.key]">
          <span class="ht-group__title">
            <component :is="collapsed.has(g.key) ? ChevronRight : ChevronDown" :size="14" aria-hidden="true" />
            <UiLetterBadge :letter="g.project.letter" :tint="g.project.tint" size="xs" />
            <strong>{{ g.label }}</strong>
            <span class="ht-muted tnum">
              {{ t('hosts.count', summaries[g.key].count) }}<template v-if="summaries[g.key].problems">
                · <span class="is-warn">{{ t('hosts.needAttention', summaries[g.key].problems) }}</span></template
              >
            </span>
          </span>
          <span v-for="c in METRIC_COLS" :key="c.key" class="ht-num ht-muted tnum" :title="t('hosts.table.avgTitle', { metric: c.label })">
            {{ t('hosts.table.avg', { v: pct(summaries[g.key][c.key]) }) }}
          </span>
          <span class="col-load" />
          <span class="col-net" />
          <span class="ht-num tnum col-ctr" :class="{ 'is-warn': summaries[g.key].running < summaries[g.key].total }">{{ summaries[g.key].running }}/{{ summaries[g.key].total }}</span>
          <span v-if="alerts" class="ht-num tnum col-alerts" :class="{ 'is-crit': summaries[g.key].alerts }">{{ summaries[g.key].alerts || '—' }}</span>
          <span class="col-up" />
          <span class="col-trend" />
        </template>
      </button>

      <template v-if="!collapsed.has(g.key)">
        <RouterLink
          v-for="r in g.rows.slice(0, limitOf(g.key))"
          :key="r.id"
          :to="`/hosts/${r.id}`"
          class="ht-row ht-host"
          :class="{ 'is-off': !r.host.online }"
          role="row"
        >
          <span class="ht-name" role="cell">
            <UiStatusDot :status="r.status" />
            <strong>{{ r.id }}</strong>
            <UiLetterBadge v-if="!g.label" :letter="r.project.letter" :tint="r.project.tint" size="xs" :title="r.project.name" />
            <span v-if="r.host.online" class="ht-meta">{{ r.host.os }} · {{ r.host.cores }} vCPU · {{ t('hosts.unit.gbN', { n: r.host.ramGb }) }}</span>
            <span v-else class="ht-meta is-crit">{{ t('hosts.table.silent', { min: r.host.silentMin }) }}</span>
          </span>

          <span v-for="c in METRIC_COLS" :key="c.key" class="ht-metric" role="cell">
            <span class="tnum" :class="level(c.key, r[c.key], r.host)">{{ pct(r[c.key]) }}</span>
            <span class="ht-bar" :class="level(c.key, r[c.key], r.host)"><span :style="{ width: `${r[c.key] ?? 0}%` }" /></span>
          </span>

          <span class="ht-num tnum col-load" role="cell" :class="level('load', r.load, r.host)" :title="t('hosts.host.loadSub', r.host.cores)">
            {{ num(r.load, 2) }}
          </span>
          <span class="ht-num tnum ht-muted col-net" role="cell">{{ r.net == null ? '—' : t('hosts.table.net', { v: num(r.net) }) }}</span>
          <span
            class="ht-num tnum col-ctr"
            role="cell"
            :class="{ 'is-warn': r.ctrDown && r.host.online }"
            :title="r.ctrDown ? t('containers.table.problems', r.ctrDown) : t('hosts.table.allRunning')"
          >
            {{ r.host.containers.running }}/{{ r.host.containers.total }}
          </span>
          <span v-if="alerts" class="ht-num col-alerts" role="cell">
            <UiBadge v-if="r.alerts" tone="crit">{{ r.alerts }}</UiBadge>
            <span v-else class="ht-muted">—</span>
          </span>
          <span class="ht-num tnum ht-muted col-up" role="cell">
            {{ uptimeText(r.host) }}
            <small v-if="r.agentOld" class="ht-agent" :title="t('hosts.table.agentOld', { v: r.host.agent })">{{ r.host.agent }}</small>
          </span>
          <span class="col-trend" role="cell">
            <Sparkline
              v-if="r.host.online"
              :values="r.trend"
              :width="80"
              :height="20"
              :domain="[0, 100]"
            />
          </span>
        </RouterLink>

        <button
          v-if="g.rows.length > limitOf(g.key)"
          type="button"
          class="ht-more"
          @click="shown[g.key] = limitOf(g.key) + PAGE * 2"
        >
          {{ t('hosts.showMore', { n: Math.min(PAGE * 2, g.rows.length - limitOf(g.key)), total: g.rows.length - limitOf(g.key) }) }}
        </button>
      </template>
    </section>

    <slot name="empty" />
  </div>
</template>

<style scoped>
.hosts-table {
  container-type: inline-size;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  padding: 6px 8px 8px;
}

.ht-row {
  display: grid;
  grid-template-columns:
    minmax(200px, 1fr) repeat(3, 84px) 56px 80px 64px 60px 72px 118px;
  align-items: center;
  gap: 16px;
  width: 100%;
  padding: 0 12px;
  text-align: left;
}

.ht-head {
  position: sticky;
  top: 56px;
  z-index: 2;
  height: 34px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
  background: var(--surface-card-mist);
}

.ht-group__head {
  min-height: 40px;
  margin-top: 6px;
  border-radius: 10px;
  font-size: 12.5px;
  background: rgb(var(--lift) / 0.55);
  transition: background 0.15s;
}

.ht-group__head:hover {
  background: var(--color-paper-white);
}

.ht-group__title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  white-space: nowrap;
}

.ht-group__title strong {
  flex: none;
  font-weight: 500;
}

.ht-group__title svg {
  flex: none;
  color: var(--color-slate-gray);
}

.ht-group__title .ht-muted {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ht-host {
  min-height: 42px;
  border-radius: 10px;
  font-size: 13px;
  transition: background 0.12s;
}

.ht-host + .ht-host {
  box-shadow: 0 -1px 0 var(--line);
}

.ht-host:hover {
  background: var(--color-paper-white);
  box-shadow: none;
}

.ht-host:hover + .ht-host {
  box-shadow: none;
}

.ht-name {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.ht-name strong {
  flex: none;
  font-weight: 500;
}

.ht-host.is-off .ht-name strong {
  color: var(--color-slate-gray);
}

.ht-meta {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.ht-num {
  justify-self: end;
  text-align: right;
  white-space: nowrap;
}

.ht-metric {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
}

.ht-bar {
  width: 100%;
  height: 3px;
  overflow: hidden;
  border-radius: 2px;
  background: var(--line);
}

.ht-bar span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--color-slate-gray);
  transition: width 0.5s var(--ease-out);
}

.ht-bar.is-warn span {
  background: var(--status-warn);
}

.ht-bar.is-crit span {
  background: var(--status-crit);
}

.ht-muted {
  color: var(--color-slate-gray);
}

.ht-agent {
  display: block;
  font-size: 10.5px;
  color: var(--status-warn);
}

.col-trend {
  justify-self: end;
  font-size: 11.5px;
  --spark-color: var(--series-1);
}

.ht-head .col-trend {
  white-space: nowrap;
}

.is-warn {
  color: var(--status-warn);
}

.is-crit {
  color: var(--status-crit);
}

.ht-more {
  display: block;
  width: 100%;
  margin-top: 4px;
  padding: 10px;
  border-radius: 10px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
  transition: background 0.15s, color 0.15s;
}

.ht-more:hover {
  color: var(--color-ink-black);
  background: var(--color-paper-white);
}

/* Without the alerts column */
.no-alerts .ht-row {
  grid-template-columns: minmax(200px, 1fr) repeat(3, 84px) 56px 80px 64px 72px 118px;
}

@container (max-width: 1080px) {
  .no-alerts .ht-row {
    grid-template-columns: minmax(180px, 1fr) repeat(3, 72px) 56px 64px;
  }

  .ht-row {
    grid-template-columns: minmax(180px, 1fr) repeat(3, 72px) 56px 64px 60px;
    gap: 12px;
  }

  .col-net,
  .col-up,
  .col-trend {
    display: none;
  }
}

@container (max-width: 640px) {
  .no-alerts .ht-row {
    grid-template-columns: minmax(0, 1fr) repeat(3, 52px);
  }

  .ht-row {
    grid-template-columns: minmax(0, 1fr) repeat(3, 52px);
    gap: 10px;
    padding: 0 8px;
  }

  .col-load,
  .col-ctr,
  .col-alerts,
  .ht-meta {
    display: none;
  }

  .ht-group__title .ht-muted {
    display: none;
  }
}
</style>
