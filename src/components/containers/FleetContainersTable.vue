<script setup>
import { reactive } from 'vue'
import { ArrowRight, ChevronDown, ChevronRight } from 'lucide-vue-next'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiTag from '@/components/ui/UiTag.vue'
import UiSortHeader from '@/components/ui/UiSortHeader.vue'
import { bytesMb, duration, num } from '@/lib/format'
import { t } from '@/i18n'

// Containers of the whole fleet. One row is one container; when grouped by host
// the host column is hidden, by image: the group header shows version drift.
// Rows are output in portions: with thousands of containers only the visible part is rendered.
const sort = defineModel('sort', { type: Object, required: true })
defineProps({
  groups: { type: Array, required: true },
  hideHost: { type: Boolean, default: false },
})

const PAGE = 100
const collapsed = reactive(new Set())
const shown = reactive({})
const limitOf = (key) => shown[key] ?? PAGE
const toggle = (key) => (collapsed.has(key) ? collapsed.delete(key) : collapsed.add(key))

const level = (r, warn = 0.75, crit = 0.9) => (r == null ? '' : r >= crit ? 'is-crit' : r >= warn ? 'is-warn' : '')
const groupCount = (g) =>
  g.by === 'host'
    ? t('containers.count', g.rows.length)
    : t('containers.countOnHosts', { containers: t('containers.count', g.rows.length), hosts: t('containers.onHosts', g.hosts) })
</script>

<template>
  <div class="fct" :class="{ 'no-host': hideHost }" role="table" :aria-label="t('containers.list.title')">
    <div class="fct-row fct-head" role="row">
      <UiSortHeader v-model="sort" column="name" :label="t('containers.col.container')" first="asc" />
      <UiSortHeader v-if="!hideHost" v-model="sort" column="host" :label="t('containers.col.host')" first="asc" class="col-host" />
      <UiSortHeader v-model="sort" column="state" :label="t('containers.col.state')" first="asc" />
      <UiSortHeader v-model="sort" column="cpuNow" label="CPU" align="end" />
      <UiSortHeader v-model="sort" column="memRatio" :label="t('containers.col.memLimit')" align="end" />
      <UiSortHeader v-model="sort" column="restarts" :label="t('containers.col.restarts')" align="end" class="col-narrow" />
      <UiSortHeader v-model="sort" column="startedMin" :label="t('containers.col.uptime')" align="end" class="col-narrow" />
      <span />
    </div>

    <section v-for="g in groups" :key="g.key" class="fct-group" role="rowgroup">
      <div v-if="g.label" class="fct-group__head">
        <button type="button" class="fct-group__toggle" :aria-expanded="!collapsed.has(g.key)" @click="toggle(g.key)">
          <component :is="collapsed.has(g.key) ? ChevronRight : ChevronDown" :size="14" aria-hidden="true" />
          <UiStatusDot v-if="g.host" :status="g.host.status" />
          <strong :class="{ 'is-mono': g.by === 'image' }">{{ g.label }}</strong>
          <UiLetterBadge v-if="g.project" :letter="g.project.letter" :tint="g.project.tint" size="xs" :title="g.project.name" />
          <span class="fct-muted tnum">
            {{ groupCount(g) }}
          </span>
          <UiBadge v-if="g.problems" tone="crit">{{ t('containers.table.problems', g.problems) }}</UiBadge>
        </button>

        <span v-if="g.tags" class="fct-group__tags">
          <UiBadge v-if="g.tags.length > 1" tone="warn" :title="t('containers.table.versionsTitle')">
            {{ t('containers.table.versions', g.tags.length) }}
          </UiBadge>
          <UiTag v-for="tag in g.tags.slice(0, 4)" :key="tag" :tag="tag" />
        </span>

        <span class="fct-group__sum tnum" :title="t('containers.table.sumTitle')">
          {{ num(g.cpu, 1) }} % CPU · {{ bytesMb(g.mem) }}
        </span>
        <RouterLink v-if="g.host" :to="`/hosts/${g.host.id}`" class="fct-group__link">
          {{ t('containers.table.hostLink') }} <ArrowRight :size="13" aria-hidden="true" />
        </RouterLink>
        <RouterLink v-if="g.serviceId" :to="`/services/${g.serviceId}`" class="fct-group__link">
          {{ t('services.open') }} <ArrowRight :size="13" aria-hidden="true" />
        </RouterLink>
      </div>

      <template v-if="!collapsed.has(g.key)">
        <RouterLink
          v-for="c in g.rows.slice(0, limitOf(g.key))"
          :key="c.id"
          :to="`/hosts/${c.host}/containers/${c.name}`"
          class="fct-row fct-item"
          :class="{ 'is-quiet': c.stateKey === 'stopped' || c.stateKey === 'silent' }"
          role="row"
        >
          <span class="fct-name" role="cell">
            <UiStatusDot :status="c.state.dot" />
            <span class="fct-title">
              <strong>{{ c.name }}</strong>
              <small>{{ c.image }}</small>
            </span>
          </span>
          <span v-if="!hideHost" class="fct-host col-host" role="cell">
            <UiLetterBadge :letter="c.project.letter" :tint="c.project.tint" size="xs" :title="c.project.name" />
            <span>{{ c.host }}</span>
          </span>
          <span class="fct-state" role="cell">
            <UiBadge :tone="c.state.tone">{{ c.state.label }}</UiBadge>
            <small v-if="c.reason && c.stateKey !== 'stopped'" :title="c.reason">{{ c.reason }}</small>
          </span>
          <span class="fct-metric is-cpu" role="cell">
            <span class="tnum" :class="level((c.cpuNow ?? 0) / 100, 0.6, 0.85)">
              {{ c.cpuNow == null ? '—' : `${num(c.cpuNow, 1)} %` }}
            </span>
          </span>
          <span class="fct-metric is-mem" role="cell" :title="t('containers.chart.limit', { v: bytesMb(c.memLimitMb) })">
            <span class="tnum" :class="level(c.memRatio)">
              {{ bytesMb(c.memNow) }}<small v-if="c.memNow != null"> / {{ bytesMb(c.memLimitMb) }}</small>
            </span>
            <span class="fct-bar" :class="level(c.memRatio)"><span :style="{ width: `${(c.memRatio ?? 0) * 100}%` }" /></span>
          </span>
          <span class="fct-num tnum col-narrow" role="cell" :class="{ 'is-crit': c.restarts > 2 }">{{ c.restarts }}</span>
          <span class="fct-num tnum fct-muted col-narrow" role="cell">
            {{ c.status === 'running' ? duration(c.startedMin) : '—' }}
          </span>
          <ChevronRight class="fct-go" :size="15" aria-hidden="true" />
        </RouterLink>

        <button v-if="g.rows.length > limitOf(g.key)" type="button" class="fct-more" @click="shown[g.key] = limitOf(g.key) + PAGE * 2">
          {{ t('hosts.showMore', { n: Math.min(PAGE * 2, g.rows.length - limitOf(g.key)), total: g.rows.length - limitOf(g.key) }) }}
        </button>
      </template>
    </section>
  </div>
</template>

<style scoped>
.fct {
  container-type: inline-size;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  padding: 6px 8px 8px;
}

.fct-row {
  display: grid;
  grid-template-columns:
    minmax(200px, 1.4fr) minmax(120px, 0.7fr) minmax(140px, 1fr) 72px 130px 64px 60px 16px;
  align-items: center;
  gap: 16px;
  padding: 0 12px;
}

.fct.no-host .fct-row {
  grid-template-columns: minmax(200px, 1.4fr) minmax(140px, 1fr) 72px 130px 64px 60px 16px;
}

.fct-head {
  position: sticky;
  top: 56px;
  z-index: 2;
  height: 34px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
  background: var(--surface-card-mist);
}

.fct-group__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 12px;
  min-height: 40px;
  margin-top: 6px;
  padding: 4px 12px;
  border-radius: 10px;
  font-size: 12.5px;
  background: rgb(var(--lift) / 0.55);
}

.fct-group__toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  font: inherit;
  text-align: left;
}

.fct-group__toggle strong {
  font-weight: 500;
}

.fct-group__toggle svg {
  flex: none;
  color: var(--color-slate-gray);
}

.is-mono {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.fct-group__tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}

.fct-group__sum {
  margin-left: auto;
  color: var(--color-slate-gray);
}

.fct-group__link {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--color-slate-gray);
  transition: color 0.15s;
}

.fct-group__link:hover {
  color: var(--color-ink-black);
}

.fct-item {
  min-height: 50px;
  padding-block: 6px;
  border-radius: 10px;
  font-size: 13px;
  transition: background 0.12s;
}

.fct-item + .fct-item {
  box-shadow: 0 -1px 0 var(--line);
}

.fct-item:hover,
.fct-item:hover + .fct-item {
  box-shadow: none;
}

.fct-item:hover {
  background: var(--color-paper-white);
}

.fct-item.is-quiet .fct-title strong {
  color: var(--color-slate-gray);
}

.fct-name,
.fct-host {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.fct-host span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fct-title {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.fct-title strong {
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fct-title small,
.fct-state small {
  font-size: 11.5px;
  color: var(--color-ash-gray);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fct-state {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 3px;
  min-width: 0;
}

.fct-state small {
  max-width: 100%;
}

.fct-metric {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
  width: 100%;
  white-space: nowrap;
}

.fct-metric small {
  color: var(--color-ash-gray);
}

.fct-bar {
  width: 100%;
  height: 3px;
  overflow: hidden;
  border-radius: 2px;
  background: var(--line);
}

.fct-bar span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--color-slate-gray);
  transition: width 0.5s var(--ease-out);
}

.fct-bar.is-warn span {
  background: var(--status-warn);
}

.fct-bar.is-crit span {
  background: var(--status-crit);
}

.fct-num {
  justify-self: end;
  text-align: right;
}

.fct-muted {
  color: var(--color-slate-gray);
}

.is-warn {
  color: var(--status-warn);
}

.is-crit {
  color: var(--status-crit);
}

.fct-go {
  color: var(--color-smoke-gray);
  transition: transform 0.2s var(--ease-out), color 0.2s;
}

.fct-item:hover .fct-go {
  color: var(--color-ink-black);
  transform: translateX(2px);
}

.fct-more {
  display: block;
  width: 100%;
  margin-top: 4px;
  padding: 10px;
  border-radius: 10px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
  transition: background 0.15s, color 0.15s;
}

.fct-more:hover {
  color: var(--color-ink-black);
  background: var(--color-paper-white);
}

@container (max-width: 900px) {
  .fct-row,
  .fct.no-host .fct-row {
    grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) 64px 110px 16px;
    gap: 12px;
  }

  .col-host,
  .col-narrow {
    display: none;
  }
}

@container (max-width: 560px) {
  .fct-head {
    display: none;
  }

  .fct-row,
  .fct.no-host .fct-row {
    grid-template-columns: minmax(0, 1fr) 90px 14px;
    grid-template-areas:
      'name mem go'
      'state cpu go';
    row-gap: 4px;
    padding: 10px 8px;
  }

  .fct-name { grid-area: name; }
  .fct-state { grid-area: state; padding-left: 15px; }
  .fct-metric.is-cpu { grid-area: cpu; }
  .fct-metric.is-mem { grid-area: mem; }
  .fct-go { grid-area: go; }

  .fct-group__sum {
    display: none;
  }
}
</style>
