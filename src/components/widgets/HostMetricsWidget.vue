<script setup>
import { computed, ref } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiDelta from '@/components/ui/UiDelta.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import AreaChart from '@/components/charts/AreaChart.vue'
import Sparkline from '@/components/charts/Sparkline.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { useElementSize } from '@/composables/useElementSize'
import { metricValue, withUnit, mean, lastValue } from '@/lib/format'
import { hostStatus, projectById } from '@/lib/fleet'
import { limitsFor, levelOf } from '@/lib/metrics'
import { PROJECTS } from '@/data/mock'
import { t } from '@/i18n'

// The widget always shows a specific host: averaging over different machines
// hides problem nodes, so there is no average here.

const tel = useTelemetry()
const { state } = tel

// ——— Parameter ———
const metricOptions = tel.METRICS.map((m) => ({ value: m.key, label: m.label }))
const metricKey = computed({
  get: () => state.metric,
  set: (v) => (state.metric = v),
})
const metric = computed(() => tel.METRICS.find((m) => m.key === state.metric))

// ——— Selected host ———
const host = computed(() => tel.hostById(state.focusHost) ?? tel.onlineHosts.value[0])
const project = computed(() => projectById(host.value.project))
const series = computed(() => state.series[host.value.id][metric.value.key])
const current = computed(() => lastValue(series.value))
const isSilent = computed(() => !host.value.online)

const delta = computed(() => {
  if (isSilent.value) return null
  const prev = mean(series.value.slice(0, -1))
  if (current.value == null || !prev) return null
  return ((current.value - prev) / prev) * 100
})

const limits = computed(() => limitsFor(metric.value, host.value))
const level = computed(() => levelOf(current.value, metric.value, host.value))

const chartDomain = computed(() => {
  const m = metric.value
  if (m.max) return [0, m.max]
  if (m.key === 'temp') return [20, 100]
  if (m.key === 'load') {
    const peak = Math.max(...series.value.filter((v) => v != null), 0)
    return [0, Math.max(host.value.cores * 1.15, peak * 1.15)]
  }
  return null
})

const threshold = computed(() =>
  limits.value ? { value: limits.value.crit, label: t('widgets.hostMetrics.threshold', { value: withUnit(limits.value.crit, metric.value) }) } : null,
)

const format = (v) => withUnit(v, metric.value)

// The minimum chart height grows with the width; beyond that it fills the card height
const main = ref(null)
const { width: mainWidth, height: mainHeight } = useElementSize(main)
const chartHeight = computed(() => Math.round(Math.min(280, Math.max(170, mainWidth.value * 0.26))))

// How many rows fit next to the chart; in one column always 5
const root = ref(null)
const { width: rootWidth } = useElementSize(root)
const ROW_H = 40
const rowLimit = computed(() => {
  if (rootWidth.value <= 640) return 5
  return Math.min(9, Math.max(5, Math.floor((mainHeight.value - 34) / ROW_H)))
})

// ——— Host list ———
const projectFilter = ref('all')
const filterOptions = [{ id: 'all', name: t('nav.allProjects') }, ...PROJECTS]

function setFilter(id) {
  projectFilter.value = id
  const inFilter = id === 'all' || host.value.project === id
  if (!inFilter) state.focusHost = rowsAll.value[0]?.host.id ?? state.focusHost
}

const rowsAll = computed(() =>
  tel.HOSTS.filter((h) => projectFilter.value === 'all' || h.project === projectFilter.value)
    .map((h) => ({
      host: h,
      value: tel.hostValue(h.id, metric.value.key),
      values: state.series[h.id][metric.value.key],
      level: levelOf(tel.hostValue(h.id, metric.value.key), metric.value, h),
    }))
    .sort((a, b) => (b.host.online - a.host.online) || (b.value ?? -1) - (a.value ?? -1)),
)

const rows = computed(() => {
  const top = rowsAll.value.slice(0, rowLimit.value)
  const selected = rowsAll.value.find((r) => r.host.id === host.value.id)
  if (selected && !top.includes(selected)) top[top.length - 1] = selected
  return top
})

const onlineCount = tel.onlineHosts.value.length
</script>

<template>
  <UiCard ref="root" variant="tint" tint="blue" class="hosts-widget" :aria-label="t('widgets.hostMetrics.label')">
    <header class="hw__top">
      <h3 class="hw__title">{{ t('nav.hosts') }}</h3>
      <span class="hw__count tnum">{{ t('widgets.onlineOf', { n: onlineCount, total: tel.HOSTS.length }) }}</span>
      <UiLinkMore to="/hosts" class="hw__all">{{ t('widgets.hostMetrics.allHosts') }}</UiLinkMore>
    </header>

    <div class="hw">
      <section ref="main" class="hw__detail" aria-live="polite">
        <div class="hw__head">
          <Transition name="hw-swap" mode="out-in">
            <div :key="host.id" class="hw__host">
              <RouterLink :to="`/hosts/${host.id}`" class="hw__host-name">
                <UiStatusDot :status="hostStatus(host)" />
                {{ host.id }}
              </RouterLink>
              <div class="hw__host-meta">
                <span class="hw__host-project">
                  <UiLetterBadge :letter="project.letter" :tint="project.tint" size="xs" />
                  {{ project.name }}
                </span>
                <span>{{ host.os }} · {{ host.arch }} · {{ host.cores }} vCPU</span>
              </div>
            </div>
          </Transition>

          <div class="hw__value" :class="`is-${level}`">
            <template v-if="!isSilent">
              <div class="hw__big tnum">
                {{ metricValue(current, metric) }}<span v-if="metric.unit" class="hw__unit">{{ metric.unit }}</span>
              </div>
              <UiDelta :value="delta" :note="t('widgets.hostMetrics.vsAverage')" />
            </template>
            <template v-else>
              <div class="hw__big hw__big--muted">{{ t('widgets.noData') }}</div>
              <span class="hw__silent">{{ t('widgets.agentSilent', { n: host.silentMin }) }}</span>
            </template>
          </div>
        </div>

        <UiSegmented v-model="metricKey" :options="metricOptions" variant="plain" size="sm" :label="t('widgets.hostMetrics.metric')" class="hw__tabs" />

        <AreaChart
          :values="series"
          :labels="tel.axisLabels.value"
          :tip-labels="tel.labels.value"
          :format="format"
          :height="chartHeight"
          :domain="chartDomain"
          :threshold="threshold"
          :floor="0"
          fill
        />
      </section>

      <aside class="hw__side" :aria-label="t('widgets.hostMetrics.pickHost')">
        <div class="hw__filter" role="group" :aria-label="t('widgets.hostMetrics.projectFilter')">
          <button
            v-for="f in filterOptions"
            :key="f.id"
            type="button"
            class="hw__chip"
            :class="{ 'is-active': projectFilter === f.id, 'is-text': f.id === 'all' }"
            :aria-pressed="projectFilter === f.id"
            :title="f.name"
            @click="setFilter(f.id)"
          >
            <template v-if="f.id === 'all'">{{ t('common.all') }}</template>
            <UiLetterBadge v-else :letter="f.letter" :tint="f.tint" size="xs" />
          </button>
          <span class="hw__side-unit">{{ metric.label }}<template v-if="metric.unit">, {{ metric.unit }}</template></span>
        </div>

        <TransitionGroup tag="ul" name="hw-row" class="hw__list">
          <li v-for="r in rows" :key="r.host.id">
            <button
              type="button"
              class="hw__row"
              :class="{ 'is-active': r.host.id === host.id }"
              :aria-pressed="r.host.id === host.id"
              @click="state.focusHost = r.host.id"
            >
              <UiStatusDot :status="hostStatus(r.host)" />
              <span class="hw__row-name">{{ r.host.id }}</span>
              <Sparkline :values="r.values" :width="46" :height="20" class="hw__spark" />
              <span class="hw__row-val tnum" :class="`is-${r.level}`">
                {{ r.host.online ? metricValue(r.value, metric) : '—' }}
              </span>
            </button>
          </li>
        </TransitionGroup>
      </aside>
    </div>
  </UiCard>
</template>

<style scoped>
.hosts-widget {
  container-type: inline-size;
  gap: 16px;
  padding: 18px 22px 14px 20px;
}

/* ——— Card header ——— */
.hw__top {
  display: flex;
  align-items: baseline;
  gap: 10px;
}

.hw__title {
  font-size: 15px;
  font-weight: 500;
}

.hw__count {
  font-size: 13px;
  color: var(--t-mid);
}

.hw__all {
  margin-left: auto;
}

.hw {
  flex: 1;
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(256px, 34%, 360px);
  gap: 28px;
}

/* ——— Selected host ——— */
.hw__detail {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.hw__head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
}

.hw__host {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.hw__host-name {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 20px;
  font-weight: 500;
  letter-spacing: -0.3px;
  line-height: 1.2;
}

.hw__host-name:hover {
  text-decoration: underline;
  text-decoration-thickness: 1px;
  text-underline-offset: 4px;
}

.hw__host-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 2px 10px;
  font-size: 12.5px;
  line-height: 1.4;
  color: var(--t-mid);
}

.hw__host-project {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--t-ink);
}

.hw-swap-enter-active,
.hw-swap-leave-active {
  transition: opacity 0.15s, transform 0.18s var(--ease-out);
}

.hw-swap-enter-from {
  opacity: 0;
  transform: translateY(4px);
}

.hw-swap-leave-to {
  opacity: 0;
}

.hw__value {
  --v-color: var(--t-accent);
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  flex: none;
}

.hw__value.is-warn { --v-color: var(--status-warn); }
.hw__value.is-crit { --v-color: var(--status-crit); }

.hw__big {
  font-size: 30px;
  font-weight: 500;
  letter-spacing: -0.6px;
  line-height: 1.1;
  color: var(--v-color);
  transition: color 0.3s;
}

.hw__big--muted {
  font-size: 20px;
  color: var(--t-mid);
}

.hw__unit {
  margin-left: 3px;
  font-size: 16px;
  font-weight: 450;
  letter-spacing: 0;
  color: var(--t-mid);
}

.hw__silent {
  font-size: 12.5px;
  color: var(--status-crit);
}

.hw__tabs {
  margin: 14px 0 10px;
  align-self: flex-start;
}

/* ——— Host list ——— */
.hw__side {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding-left: 24px;
  border-left: 1px solid var(--t-line);
}

.hw__filter {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-bottom: 8px;
}

.hw__chip {
  height: 26px;
  min-width: 26px;
  display: inline-grid;
  place-items: center;
  border-radius: 9999px;
  opacity: 0.55;
  transition: opacity 0.15s, background 0.15s;
}

.hw__chip.is-text {
  padding: 0 10px;
  font-size: 12.5px;
  color: var(--t-ink);
}

.hw__chip:hover {
  opacity: 1;
}

.hw__chip.is-active {
  opacity: 1;
  background: var(--color-paper-white);
}

.hw__side-unit {
  margin-left: auto;
  font-size: 12px;
  color: var(--t-mid);
  white-space: nowrap;
}

.hw__list {
  position: relative;
}

.hw__list li + li {
  border-top: 1px solid var(--t-line);
}

.hw-row-move {
  transition: transform 0.4s var(--ease-out);
}

.hw-row-enter-active {
  transition: opacity 0.25s;
}

.hw-row-leave-active {
  position: absolute;
  width: 100%;
  transition: opacity 0.15s;
}

.hw-row-enter-from,
.hw-row-leave-to {
  opacity: 0;
}

.hw__row {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto 44px;
  align-items: center;
  gap: 10px;
  width: calc(100% + 12px);
  height: 40px;
  margin: 0 -6px;
  padding: 0 6px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
  transition: background 0.15s;
}

.hw__row:hover {
  background: rgb(255 255 255 / 0.5);
}

.hw__row.is-active {
  background: var(--color-paper-white);
}

.hw__row-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--t-mid);
}

.hw__row.is-active .hw__row-name {
  color: var(--t-ink);
  font-weight: 500;
}

.hw__spark {
  color: var(--t-mid);
  opacity: 0.7;
}

.hw__row.is-active .hw__spark {
  color: var(--t-accent);
  opacity: 1;
}

.hw__row-val {
  text-align: right;
  color: var(--t-ink);
}

.hw__row-val.is-warn { color: var(--status-warn); font-weight: 500; }
.hw__row-val.is-crit { color: var(--status-crit); font-weight: 500; }

@container (max-width: 600px) {
  .hw {
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }
  .hw__side {
    padding: 14px 0 0;
    border-left: 0;
    border-top: 1px solid var(--t-line);
  }
}

@container (max-width: 420px) {
  .hw__head {
    flex-direction: column;
    gap: 10px;
  }
  .hw__value {
    align-items: flex-start;
  }
  .hw__count {
    display: none;
  }
}
</style>
