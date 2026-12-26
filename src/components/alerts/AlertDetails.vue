<script setup>
import { computed, watch } from 'vue'
import { BellOff, Check, FileText, LineChart, MessageSquareText, Server, Undo2, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import ChannelBadge from '@/components/notifications/ChannelBadge.vue'
import AlertLabels from './AlertLabels.vue'
import { useAlertDetails, useAlerting } from '@backend/alerting'
import { useAction } from '@/composables/useAction'
import { useAuth } from '@/composables/useAuth'
import { causeText, countLink, forLabel, isLogRule, renderTemplate, ruleText, ruleWhen, severityInfo, situationLink } from '@/lib/alerting'
import { unitFormat } from '@/lib/promql/format'
import { duration } from '@/lib/format'
import { clock, stamp } from '@/lib/time'
import { t } from '@/i18n'

// Alert card: what fired, the query chart with the threshold,
// a timeline and where the notifications went.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ alert: { type: Object, default: null } })
const emit = defineEmits(['silence', 'edit-rule'])

const al = useAlerting()
const auth = useAuth()
const { busy, error, run } = useAction()

const a = computed(() => props.alert)
const sev = computed(() => severityInfo(a.value?.rule.severity))
const summary = computed(() => (a.value && !(a.value.line && !a.value.rule.summary) ? renderTemplate(a.value.rule.summary || a.value.rule.name, a.value.labels, a.value.valueText) : ''))

const { chart: found, count, timeline: events, deliveries } = useAlertDetails(() => (open.value ? a.value : null))
// The series of this very instance
const chart = computed(() => {
  const c = found.value
  if (!a.value || !c) return null
  const vals = c.values.filter((v) => v != null)
  const top = Math.max(0, ...vals.map(Math.abs))
  const f = unitFormat(c.unit, top)
  const l = a.value.labels
  return {
    series: [{ name: l.container ?? l.host ?? l.service ?? a.value.rule.name, values: c.values.map((v) => (v == null ? null : v / f.scale)) }],
    labels: c.times.map((ms) => clock(ms)),
    threshold: c.op ? { value: c.threshold / f.scale, label: `${c.op} ${c.threshold}` } : null,
    decimals: f.decimals,
    max: f.suffix === '%' && top <= 100 ? 100 : null, // percentages: a scale up to 100 if the values do not go beyond it
  }
})

const timeline = computed(() => {
  const list = events.value.slice(0, 8)
  return a.value?.state === 'pending' ? [{ id: 'pending', ts: a.value.since, type: 'pending' }, ...list] : list
})
watch(open, () => (error.value = ''))
const EVENT_TEXT = Object.fromEntries(['fired', 'resolved', 'pending', 'acked', 'unacked'].map((k) => [k, t(`alerts.details.event.${k}`)]))
const DELIVERY = {
  ok: ['ok', t('notifications.delivery.ok')],
  error: ['crit', t('notifications.delivery.error')],
  silenced: ['muted', t('notifications.delivery.silenced')],
  skipped: ['muted', t('notifications.delivery.skipped')],
  queued: ['warn', t('notifications.delivery.queued')],
}

const host = computed(() => a.value?.labels.host)
const channels = computed(() => al.state.channels.filter((c) => a.value?.route.channels.includes(c.id)))
const logsLink = computed(() => {
  if (a.value.line) return situationLink(a.value.line)
  if (count.value) return countLink(count.value, a.value.firedAt)
  const q = { from: String(a.value.since - 10 * 60000), to: String(Date.now()) }
  if (host.value) q.host = host.value
  if (a.value.labels.container) q.name = a.value.labels.container
  return { path: '/logs', query: q }
})
// A ready question about this alert: where and when it fired
const aiLink = computed(() => {
  const l = a.value.labels
  const where = [l.host && t('alerts.details.askHost', { name: `@${l.host}` }), l.container && t('alerts.details.askContainer', { name: `@${l.container}` }), l.service && t('alerts.details.askService', { name: `@${l.service}` }), l.mount && t('alerts.details.askMount', { name: l.mount })]
  const facts = [...where, t('alerts.details.askSince', { time: stamp(a.value.firedAt ?? a.value.since) })].filter(Boolean).join(', ')
  return { path: '/ai', query: { ask: t('alerts.details.askText', { name: a.value.rule.name, facts }) } }
})
const minutes = (ms) => Math.max(1, Math.round((Date.now() - ms) / 60000))

</script>

<template>
  <UiModal v-model:open="open" :width="860" :max-height="820" :label="t('alerts.details.label')">
    <div v-if="a" class="adet">
      <header class="adet__head">
        <div>
          <p class="adet__kicker">
            <UiBadge :tone="a.status === 'firing' ? sev.tone : a.status === 'pending' ? 'warn' : 'muted'">{{ sev.label }}</UiBadge>
            <span v-if="a.status === 'firing'">{{ t('alerts.details.firingFor', { d: duration(minutes(a.firedAt)) }) }}</span>
            <span v-else-if="a.status === 'pending'">{{ a.rule.for == null ? t('alerts.status.pending') : t('alerts.details.pendingFor', { for: forLabel(a.rule.for) }) }}</span>
            <span v-else-if="a.status === 'acked'">{{ t('alerts.details.ackedBy', { who: a.ack.by, time: clock(a.ack.at) }) }}</span>
            <span v-else-if="a.status === 'silenced'">{{ a.silence.endsAt ? t('alerts.details.silencedUntil', { time: stamp(a.silence.endsAt) }) : t('alerts.status.silenced') }}</span>
          </p>
          <h2>{{ a.rule.name }}</h2>
          <p v-if="summary" class="adet__summary">{{ summary }}</p>
        </div>
        <button type="button" class="adet__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="adet__actions">
        <template v-if="al.canAct(al.projectOf(a.labels))">
          <UiButton v-if="!a.ack" variant="primary" size="sm" :disabled="busy" @click="run(() => al.ack(a))"><Check />{{ t('alerts.actions.ack') }}</UiButton>
          <UiButton v-else variant="ghost" size="sm" :disabled="busy" @click="run(() => al.unack(a))"><Undo2 />{{ t('alerts.actions.unack') }}</UiButton>
          <UiButton v-if="!a.silence" variant="ghost" size="sm" @click="emit('silence', a)"><BellOff />{{ t('alerts.actions.silence') }}</UiButton>
        </template>
        <UiButton v-if="auth.aiOn.value" variant="ghost" size="sm" as="RouterLink" :to="aiLink"><MessageSquareText />{{ t('alerts.details.ask') }}</UiButton>
        <UiButton v-if="host" variant="quiet" size="sm" as="RouterLink" :to="`/hosts/${host}`"><Server />{{ t('alerts.details.host') }}</UiButton>
        <UiButton variant="quiet" size="sm" as="RouterLink" :to="logsLink"><FileText />{{ t('alerts.details.logs') }}</UiButton>
        <UiButton v-if="a.rule.query && a.rule.kind !== 'count'" variant="quiet" size="sm" as="RouterLink" :to="{ path: '/metrics', query: { q: a.rule.query } }"><LineChart />{{ t('alerts.details.query') }}</UiButton>
      </div>

      <div class="adet__body">
        <section class="adet__main">
          <p v-if="error" class="adet__err" role="alert">{{ error }}</p>
          <div class="adet__labels"><AlertLabels :labels="a.labels" :limit="10" /></div>
          <div v-if="a.line" class="adet__line">
            <div>
              <span>{{ t('alerts.log.line') }}</span>
              <span class="tnum">{{ stamp(Date.parse(a.line.time), { sec: true }) }} · {{ a.line.name }}</span>
            </div>
            <pre>{{ a.line.text }}</pre>
            <p>
              <b class="tnum">{{ t('alerts.log.lines', { n: a.value }, a.value) }}</b>
              <RouterLink :to="logsLink">{{ t('alerts.log.situation') }}</RouterLink>
            </p>
          </div>
          <div v-if="causeText(a.cause) || a.cause?.line" class="adet__line">
            <div><span>{{ t('alerts.cause.title') }}</span></div>
            <p v-if="causeText(a.cause)" class="adet__why">{{ causeText(a.cause) }}</p>
            <template v-if="a.cause.line">
              <div><span>{{ t('alerts.cause.wrote') }}</span></div>
              <pre>{{ a.cause.line }}</pre>
            </template>
          </div>
          <div v-if="chart" class="adet__chart">
            <div class="adet__chart-head">
              <span>{{ t('alerts.details.valueNow') }}</span>
              <b class="tnum">{{ a.valueText }}</b>
            </div>
            <TimeChart :series="chart.series" :labels="chart.labels" :threshold="chart.threshold" :decimals="chart.decimals" :max="chart.max" :height="170" :colors="[sev.color]" />
          </div>
          <code v-if="a.rule.query || isLogRule(a.rule)" class="adet__expr">{{ ruleText(a.rule) }} · {{ ruleWhen(a.rule) }}</code>
          <button v-if="(a.rule.query || isLogRule(a.rule)) && al.canRule(a.rule.project)" type="button" class="adet__rule" @click="emit('edit-rule', a.rule)">{{ t('alerts.details.openRule') }}</button>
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

          <h3 v-if="al.seesNotify.value">{{ t('alerts.details.notifications') }}</h3>
          <ul v-if="al.seesNotify.value" class="adet__deliveries">
            <li v-for="d in deliveries" :key="d.id + d.ts">
              <ChannelBadge :channel="d.channel" />
              <UiBadge :tone="DELIVERY[d.status][0]">{{ DELIVERY[d.status][1] }}</UiBadge>
              <time class="tnum">{{ clock(d.ts) }}</time>
            </li>
            <li v-if="!deliveries.length" class="adet__muted">
              <template v-if="a.status === 'pending' && a.rule.for != null">{{ t('alerts.details.willSend', { for: forLabel(a.rule.for) }) }}</template>
              <template v-else>{{ t('alerts.details.notSent') }}</template>
              <span class="adet__route">
                <ChannelBadge v-for="c in channels" :key="c.id" :channel="c" compact />
                <template v-if="!channels.length">{{ t('alerts.rule.routeNowhere') }}</template>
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

.adet__line {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 14px;
  border-radius: 14px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.adet__line div,
.adet__line p {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 4px 12px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.adet__line .adet__why {
  font-size: 13.5px;
  color: var(--color-ink-black);
}

.adet__line pre {
  overflow: auto;
  max-height: 180px;
  margin: 0;
  padding: 10px 12px;
  border-radius: 10px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  background: var(--surface-card-mist);
}

.adet__line b {
  font-weight: 500;
  color: var(--color-ink-black);
}

.adet__line a {
  color: var(--blue-accent);
}

.adet__line a:hover {
  text-decoration: underline;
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

.adet__err {
  font-size: 12.5px;
  color: var(--status-crit);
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
