<script setup>
import { computed } from 'vue'
import { BellOff, Check, FileText, LineChart, Server, Undo2, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import ChannelBadge from '@/components/notifications/ChannelBadge.vue'
import AlertLabels from './AlertLabels.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { useAlerting } from '@/composables/useAlerting'
import { metricStore } from '@/data/metricsMock'
import { forLabel, renderTemplate, ruleExpr, severityInfo } from '@/lib/alerting'
import { labelString } from '@/lib/promql/format'
import { duration } from '@/lib/format'
import { clock, stamp } from '@/lib/time'
import { t } from '@/i18n'

// Alert card: what fired, the query chart with the threshold,
// a timeline and where the notifications went.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ alert: { type: Object, default: null } })
const emit = defineEmits(['silence', 'edit-rule'])

const tel = useTelemetry()
const al = useAlerting()

const a = computed(() => props.alert)
const sev = computed(() => severityInfo(a.value?.rule.severity))
const summary = computed(() => (a.value ? renderTemplate(a.value.rule.summary || a.value.rule.name, a.value.labels, a.value.valueText) : ''))

// The series of this very instance
const chart = computed(() => {
  if (!a.value) return null
  void tel.state.anchor
  const ev = al.evaluation.value[a.value.ruleId]
  if (!ev) return null
  const own = a.value.key.slice(a.value.ruleId.length + 1)
  const s = ev.query.find((q) => {
    const { __name__, ...base } = q.labels
    return labelString(base) === own
  })
  if (!s) return null
  const r = a.value.rule
  return {
    series: [{ name: a.value.labels.container ?? a.value.labels.host ?? a.value.labels.service ?? r.name, values: s.values.map((v) => (v == null ? null : v / ev.format.scale)) }],
    threshold: r.op ? { value: Number(r.threshold) / ev.format.scale, label: `${r.op} ${r.threshold}` } : null,
    decimals: ev.format.decimals,
  }
})
const labels = computed(() => {
  void tel.state.anchor
  return metricStore(tel).times.map((ms) => clock(ms))
})

const timeline = computed(() => {
  if (!a.value) return []
  const out = al.history.value.filter((e) => e.key === a.value.key).slice(0, 8)
  if (a.value.state === 'pending') out.unshift({ id: 'pending', ts: a.value.since, type: 'pending' })
  return out
})
const deliveries = computed(() => (a.value ? al.deliveries.value.filter((d) => d.id.startsWith(`${a.value.key}@`)).slice(0, 8) : []))
const EVENT_TEXT = Object.fromEntries(['fired', 'resolved', 'pending', 'acked', 'unacked'].map((k) => [k, t(`alerts.details.event.${k}`)]))
const DELIVERY = {
  ok: ['ok', t('notifications.delivery.ok')],
  error: ['crit', t('notifications.delivery.error')],
  silenced: ['muted', t('notifications.delivery.silenced')],
  skipped: ['muted', t('notifications.delivery.skipped')],
}

const host = computed(() => a.value?.labels.host)
const logsLink = computed(() => {
  const q = { from: String(a.value.since - 10 * 60000), to: String(Date.now()) }
  if (host.value) q.host = host.value
  if (a.value.labels.container) q.name = a.value.labels.container
  return { path: '/logs', query: q }
})
const minutes = (ms) => Math.max(1, Math.round((Date.now() - ms) / 60000))

// Percentages: a scale up to 100 if the values do not go beyond it
const percentMax = computed(() => {
  const vals = (chart.value?.series ?? []).flatMap((s) => s.values).filter((v) => v != null)
  const isPct = vals.length && props.alert?.valueText.endsWith('%')
  return isPct && Math.max(...vals) <= 100 ? 100 : null
})
</script>

<template>
  <UiModal v-model:open="open" :width="860" :max-height="820" :label="t('alerts.details.label')">
    <div v-if="a" class="adet">
      <header class="adet__head">
        <div>
          <p class="adet__kicker">
            <UiBadge :tone="a.status === 'firing' ? sev.tone : a.status === 'pending' ? 'warn' : 'muted'">{{ sev.label }}</UiBadge>
            <span v-if="a.status === 'firing'">{{ t('alerts.details.firingFor', { d: duration(minutes(a.firedAt)) }) }}</span>
            <span v-else-if="a.status === 'pending'">{{ t('alerts.details.pendingFor', { for: forLabel(a.rule.for) }) }}</span>
            <span v-else-if="a.status === 'acked'">{{ t('alerts.details.ackedBy', { who: a.ack.by, time: clock(a.ack.at) }) }}</span>
            <span v-else-if="a.status === 'silenced'">{{ t('alerts.details.silencedUntil', { time: stamp(a.silence.endsAt) }) }}</span>
          </p>
          <h2>{{ a.rule.name }}</h2>
          <p class="adet__summary">{{ summary }}</p>
        </div>
        <button type="button" class="adet__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="adet__actions">
        <UiButton v-if="!a.ack" variant="primary" size="sm" @click="al.ack(a)"><Check />{{ t('alerts.actions.ack') }}</UiButton>
        <UiButton v-else variant="ghost" size="sm" @click="al.unack(a)"><Undo2 />{{ t('alerts.actions.unack') }}</UiButton>
        <UiButton v-if="!a.silence" variant="ghost" size="sm" @click="emit('silence', a)"><BellOff />{{ t('alerts.actions.silence') }}</UiButton>
        <UiButton v-if="host" variant="quiet" size="sm" as="RouterLink" :to="`/hosts/${host}`"><Server />{{ t('alerts.details.host') }}</UiButton>
        <UiButton variant="quiet" size="sm" as="RouterLink" :to="logsLink"><FileText />{{ t('alerts.details.logs') }}</UiButton>
        <UiButton variant="quiet" size="sm" as="RouterLink" :to="{ path: '/metrics', query: { q: a.rule.query } }"><LineChart />{{ t('alerts.details.query') }}</UiButton>
      </div>

      <div class="adet__body">
        <section class="adet__main">
          <div class="adet__labels"><AlertLabels :labels="a.labels" :limit="10" /></div>
          <div v-if="chart" class="adet__chart">
            <div class="adet__chart-head">
              <span>{{ t('alerts.details.valueNow') }}</span>
              <b class="tnum">{{ a.valueText }}</b>
            </div>
            <TimeChart :series="chart.series" :labels="labels" :threshold="chart.threshold" :decimals="chart.decimals" :max="percentMax" :height="170" :colors="[sev.color]" />
          </div>
          <code class="adet__expr">{{ ruleExpr(a.rule) }} · {{ t('alerts.holdsFor', { for: forLabel(a.rule.for) }) }}</code>
          <button type="button" class="adet__rule" @click="emit('edit-rule', a.rule)">{{ t('alerts.details.openRule') }}</button>
          <p v-if="a.ack?.comment" class="adet__note">{{ t('alerts.details.ackNote', { comment: a.ack.comment, who: a.ack.by }) }}</p>
          <p v-if="a.silence" class="adet__note">{{ t('alerts.details.silenceNote', { comment: a.silence.comment, who: a.silence.author }) }}</p>
        </section>

        <aside class="adet__side">
          <h3>{{ t('alerts.details.timeline') }}</h3>
          <ol class="adet__timeline">
            <li v-for="e in timeline" :key="e.id" :class="`is-${e.type}`">
              <time class="tnum">{{ stamp(e.ts) }}</time>
              <span>{{ EVENT_TEXT[e.type] ?? e.type }}<template v-if="e.by"> · {{ e.by }}</template></span>
            </li>
            <li v-if="!timeline.length" class="adet__muted">{{ t('alerts.details.noEvents') }}</li>
          </ol>

          <h3>{{ t('alerts.details.notifications') }}</h3>
          <ul class="adet__deliveries">
            <li v-for="d in deliveries" :key="d.id + d.ts">
              <ChannelBadge :channel="d.channel" />
              <UiBadge :tone="DELIVERY[d.status][0]">{{ DELIVERY[d.status][1] }}</UiBadge>
              <time class="tnum">{{ clock(d.ts) }}</time>
            </li>
            <li v-if="!deliveries.length" class="adet__muted">
              <template v-if="a.status === 'pending'">{{ t('alerts.details.willSend', { for: forLabel(a.rule.for) }) }}</template>
              <template v-else>{{ t('alerts.details.notSent') }}</template>
              <span class="adet__route">
                <ChannelBadge v-for="cid in a.route.channels" :key="cid" :channel="al.state.channels.find((c) => c.id === cid)" compact />
              </span>
            </li>
          </ul>
        </aside>
      </div>
    </div>
  </UiModal>
</template>

<style scoped>
.adet {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.adet__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.adet__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 22px 20px 0 24px;
}

.adet__kicker {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.adet__head h2 {
  margin-top: 10px;
  font-size: 20px;
  font-weight: 500;
  letter-spacing: -0.3px;
}

.adet__summary {
  margin-top: 4px;
  font-size: 13.5px;
  color: var(--color-ink-soft);
}

.adet__x {
  display: grid;
  place-items: center;
  flex: none;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.adet__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.adet__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 16px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.adet__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 280px;
}

.adet__main {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  padding: 18px 24px 24px;
}

.adet__chart {
  padding: 12px 12px 4px;
  border-radius: 14px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.adet__chart-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin: 0 4px 8px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.adet__chart-head b {
  font-size: 18px;
  font-weight: 500;
  color: var(--color-ink-black);
}

.adet__expr {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
  word-break: break-all;
  color: var(--color-slate-gray);
}

.adet__rule {
  align-self: flex-start;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.adet__rule:hover {
  color: var(--color-ink-black);
}

.adet__note {
  padding: 10px 12px;
  border-radius: 10px;
  font-size: 12.5px;
  color: var(--color-ink-soft);
  background: var(--color-fog-white);
}

.adet__side {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 18px 20px 24px;
  border-left: 1px solid var(--border-hairline);
  background: var(--color-fog-white);
}

.adet__side h3 {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.adet__side h3:not(:first-child) {
  margin-top: 10px;
}

.adet__timeline {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding: 0 0 0 16px;
  list-style: none;
}

.adet__timeline::before {
  content: '';
  position: absolute;
  top: 6px;
  bottom: 6px;
  left: 3px;
  width: 1px;
  background: var(--border-hairline);
}

.adet__timeline li {
  position: relative;
  display: flex;
  flex-direction: column;
  font-size: 12.5px;
}

.adet__timeline li::before {
  content: '';
  position: absolute;
  top: 5px;
  left: -16px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--color-ash-gray);
}

.adet__timeline li.is-fired::before {
  background: var(--status-crit);
}

.adet__timeline li.is-pending::before {
  background: var(--status-warn);
}

.adet__timeline li.is-resolved::before {
  background: var(--status-ok);
}

.adet__timeline li.adet__muted::before {
  display: none;
}

.adet__timeline time,
.adet__deliveries time {
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.adet__deliveries {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.adet__deliveries li {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.adet__deliveries li > :first-child {
  flex: 1;
  min-width: 0;
}

.adet__deliveries li.adet__muted {
  flex-direction: column;
  align-items: flex-start;
}

.adet__route {
  display: flex;
  gap: 4px;
}

.adet__muted {
  font-size: 12.5px;
  color: var(--color-ash-gray);
}

@media (max-width: 759.98px) {
  .adet__body {
    grid-template-columns: minmax(0, 1fr);
  }

  .adet__side {
    border-left: 0;
    border-top: 1px solid var(--border-hairline);
  }
}
</style>
