<script setup>
import { computed, ref } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import { containerLoad, containerState } from '@/lib/containers'
import { bytesMb, duration, normalize, num } from '@/lib/format'
import { t } from '@/i18n'

// Host containers: state and basic readings, a row leads to the container page
const props = defineProps({
  host: { type: Object, required: true },
  containers: { type: Array, required: true },
  hostCpu: { type: Number, default: null },
})

const query = ref('')
const filter = ref('all')

const problems = computed(() => props.containers.filter((c) => containerState(c).tone !== 'ok' && c.status !== 'stopped'))
const filterOptions = computed(() => [
  { value: 'all', label: t('containers.filterAll', { n: props.containers.length }) },
  { value: 'problems', label: t('containers.filterProblems', { n: problems.value.length }) },
])

const RANK = { crit: 0, warn: 1, ok: 2, muted: 3 }

const rows = computed(() => {
  const q = normalize(query.value.trim())
  return props.containers
    .filter((c) => filter.value === 'all' || problems.value.includes(c))
    .filter((c) => !q || normalize(`${c.name} ${c.image} ${c.compose}`).includes(q))
    .map((c) => {
      const load = containerLoad(c, props.hostCpu, props.host.base.cpu)
      return {
        ...c,
        state: containerState(c),
        cpuNow: load.cpu,
        memNow: load.memMb,
        memRatio: load.memMb == null ? 0 : load.memMb / c.memLimitMb,
      }
    })
    .sort((a, b) => RANK[a.state.tone] - RANK[b.state.tone] || (b.cpuNow ?? -1) - (a.cpuNow ?? -1))
})

const level = (r, warn = 0.75, crit = 0.9) => (r >= crit ? 'is-crit' : r >= warn ? 'is-warn' : '')
</script>

<template>
  <div class="ctr-table">
    <div class="ctr-table__toolbar">
      <UiSearchInput v-model="query" :placeholder="t('containers.hostTable.search')" size="sm" class="ctr-table__search" />
      <UiSegmented v-model="filter" :options="filterOptions" size="sm" :label="t('containers.hostTable.filterAria')" />
    </div>

    <div class="ctr-table__head" aria-hidden="true">
      <span>{{ t('containers.col.container') }}</span>
      <span>{{ t('containers.col.state') }}</span>
      <span class="is-num">CPU</span>
      <span class="is-num">{{ t('containers.col.memory') }}</span>
      <span class="is-num hide-narrow">{{ t('containers.col.restarts') }}</span>
      <span class="is-num hide-narrow">{{ t('containers.col.uptime') }}</span>
      <span />
    </div>

    <TransitionGroup tag="ul" name="ctr-row" class="ctr-table__list">
      <li v-for="c in rows" :key="c.id">
        <RouterLink :to="`/hosts/${host.id}/containers/${c.name}`" class="ctr-row">
          <span class="ctr-row__name">
            <UiStatusDot :status="c.state.dot" />
            <span class="ctr-row__title">
              <strong>{{ c.name }}</strong>
              <small>{{ c.image }}</small>
            </span>
          </span>
          <span class="ctr-row__state">
            <UiBadge :tone="c.state.tone">{{ c.state.label }}</UiBadge>
            <small v-if="c.reason && c.status !== 'stopped'" :title="c.reason">{{ c.reason }}</small>
          </span>
          <span class="ctr-row__metric is-num is-cpu">
            <span class="tnum" :class="level((c.cpuNow ?? 0) / 100, 0.6, 0.85)">{{ c.cpuNow == null ? '—' : `${num(c.cpuNow, 1)} %` }}</span>
            <span class="ctr-row__bar"><span :style="{ width: `${Math.min(100, (c.cpuNow ?? 0) * 2)}%` }" /></span>
          </span>
          <span class="ctr-row__metric is-num is-mem">
            <span class="tnum" :class="level(c.memRatio)">{{ bytesMb(c.memNow) }}</span>
            <span class="ctr-row__bar" :class="level(c.memRatio)"><span :style="{ width: `${c.memRatio * 100}%` }" /></span>
          </span>
          <span class="is-num tnum hide-narrow" :class="{ 'is-crit': c.restarts > 2 }">{{ c.restarts }}</span>
          <span class="is-num tnum hide-narrow ctr-row__muted">{{ c.status === 'running' ? duration(c.startedMin) : '—' }}</span>
          <ChevronRight class="ctr-row__go" :size="16" aria-hidden="true" />
        </RouterLink>
      </li>
    </TransitionGroup>

    <p v-if="!rows.length" class="ctr-table__empty">
      {{ containers.length ? t('containers.hostTable.nothingFound') : t('containers.hostTable.noContainers') }}
    </p>
  </div>
</template>

<style scoped>
.ctr-table {
  container-type: inline-size;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  padding: 14px 8px 8px;
}

.ctr-table__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  padding: 0 8px 12px;
}

.ctr-table__search {
  flex: 1 1 220px;
  max-width: 320px;
}

.ctr-table__head,
.ctr-row {
  display: grid;
  grid-template-columns: minmax(180px, 1.6fr) minmax(130px, 1.2fr) 96px 110px 76px 72px 20px;
  align-items: center;
  gap: 16px;
  padding: 0 12px;
}

.ctr-table__head {
  height: 30px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.is-num {
  text-align: right;
  justify-self: end;
}

.ctr-table__list {
  position: relative;
}

.ctr-row {
  min-height: 56px;
  padding-block: 8px;
  border-radius: 12px;
  font-size: 13px;
  transition: background 0.15s;
}

.ctr-table__list li + li .ctr-row {
  box-shadow: 0 -1px 0 #e6e6e9;
}

.ctr-row:hover {
  background: var(--color-paper-white);
  box-shadow: none !important;
}

.ctr-row__name {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.ctr-row__title {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.ctr-row__title strong {
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ctr-row__title small,
.ctr-row__state small {
  font-size: 11.5px;
  color: var(--color-ash-gray);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ctr-row__state {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 3px;
  min-width: 0;
  max-width: 100%;
}

.ctr-row__state small {
  max-width: 100%;
}

.ctr-row__metric {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 5px;
  width: 100%;
}

.ctr-row__bar {
  width: 100%;
  height: 3px;
  overflow: hidden;
  border-radius: 2px;
  background: #e3e3e6;
}

.ctr-row__bar span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--series-1);
  transition: width 0.5s var(--ease-out);
}

.ctr-row__bar.is-warn span {
  background: var(--status-warn);
}

.ctr-row__bar.is-crit span {
  background: var(--status-crit);
}

.is-warn {
  color: var(--status-warn);
}

.is-crit {
  color: var(--status-crit);
}

.ctr-row__muted {
  color: var(--color-slate-gray);
}

.ctr-row__go {
  color: var(--color-smoke-gray);
  transition: transform 0.2s var(--ease-out), color 0.2s;
}

.ctr-row:hover .ctr-row__go {
  color: var(--color-ink-black);
  transform: translateX(2px);
}

.ctr-table__empty {
  padding: 28px 12px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.ctr-row-move {
  transition: transform 0.35s var(--ease-out);
}

.ctr-row-enter-active {
  transition: opacity 0.25s ease;
}

.ctr-row-leave-active {
  display: none;
}

.ctr-row-enter-from {
  opacity: 0;
}

@container (max-width: 820px) {
  .ctr-table__head,
  .ctr-row {
    grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr) 76px 88px 16px;
    gap: 12px;
  }

  .hide-narrow {
    display: none;
  }
}

@container (max-width: 520px) {
  .ctr-table__head {
    display: none;
  }

  .ctr-row {
    grid-template-columns: minmax(0, 1fr) 76px 16px;
    grid-template-areas:
      'name cpu go'
      'state mem go';
    row-gap: 6px;
  }

  .ctr-row__name {
    grid-area: name;
  }

  .ctr-row__state {
    grid-area: state;
    padding-left: 18px;
  }

  .ctr-row__metric.is-cpu {
    grid-area: cpu;
  }

  .ctr-row__metric.is-mem {
    grid-area: mem;
  }

  .ctr-row__go {
    grid-area: go;
  }

  .ctr-table__search {
    max-width: none;
    flex-basis: 100%;
  }
}
</style>
