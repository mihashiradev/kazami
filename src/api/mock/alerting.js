import { computed, reactive, ref, watch } from 'vue'
import { useSettings } from '@/composables/useSettings'
import { useTelemetry } from '@/composables/useTelemetry'
import { metricStore } from '@/data/metricsMock'
import { evaluateRule, isCountRule, isLogRule, newLogCondition, routeAlert, ruleHistory, silenceActive, silenced, tplText } from '@/lib/alerting'
import { BUCKETS } from '@/lib/logFields'
import { logMatrix } from '@/lib/logStore'
import { wordPattern } from '@/lib/logwatch'
import { linesOf, runCountRule, runLogRule } from './logRules'
import { channelType } from '@/lib/channels'
import { HOSTS, PROJECTS, SOURCES } from '@/data/mock'
import { amountKey, byAmount, only } from '@/data/amountMock'
import { projectOfLabels } from '@/lib/projects'
import { labelString } from '@/lib/promql/format'
import { hash } from '@/lib/random'
import { sleep } from '@/lib/time'
import { LOCALES, i18n, locale, t } from '@/i18n'

// The same alerts and notifications as in hub/alerting.js, on demo data.
// Settings are stored in localStorage; active alerts and history
// are computed from metrics on the fly, as the hub does.

const ME = t('alerts.demo.me')
const ANNA = t('alerts.demo.anna')

// ——— Initial settings ———
const m = (label, value, op = '=') => ({ label, op, value })

function seeds() {
  const now = Date.now()
  return {
    rules: only([
      {
        id: 'r-logs', kind: 'log', name: t('alerts.demo.rules.logs.name'), query: '', op: '>=', threshold: 3, for: 0, severity: 'critical', summary: '', labels: [], enabled: true, createdAt: now - 5 * 86400000,
        log: { ...newLogCondition(), words: ['payment provider timeout', 'connection re*', 'dependency * unreachable'], level: ['error'], windowMs: 900_000 },
      },
      {
        id: 'r-slow', kind: 'count', name: t('alerts.demo.rules.slow.name'), query: '| p95(rt) by name', op: '>', threshold: 0.115, for: 0, severity: 'warning', summary: tplText('alerts.demo.rules.slow.summary'), labels: [], enabled: true, createdAt: now - 2 * 86400000,
        log: { ...newLogCondition(), windowMs: 900_000 },
      },
      { id: 'r-disk', name: t('alerts.demo.rules.disk.name'), query: 'host_disk_usage_percent{mount="/"}', op: '>', threshold: 90, for: 300000, severity: 'critical', summary: tplText('alerts.demo.rules.disk.summary'), labels: [], enabled: true, createdAt: now - 40 * 86400000 },
      { id: 'r-storage', name: t('alerts.rule.tplName.storage'), query: 'host_storage_health', op: '<', threshold: 1, for: 0, severity: 'critical', summary: tplText('alerts.rule.tplSummary.storage'), labels: [], enabled: true, createdAt: now - 40 * 86400000 },
      { id: 'r-restart', name: t('alerts.demo.rules.restart.name'), query: 'increase(container_restarts_total[15m])', op: '>', threshold: 2, for: 60000, severity: 'warning', summary: tplText('alerts.demo.rules.restart.summary'), labels: [], enabled: true, createdAt: now - 40 * 86400000 },
      { id: 'r-agent', name: t('alerts.demo.rules.agent.name'), query: 'host_up', op: '==', threshold: 0, for: 120000, severity: 'critical', summary: tplText('alerts.demo.rules.agent.summary'), labels: [], enabled: true, createdAt: now - 60 * 86400000 },
      { id: 'r-health', name: t('alerts.demo.rules.health.name'), query: 'container_health_ok', op: '==', threshold: 0, for: 300000, severity: 'warning', summary: tplText('alerts.demo.rules.health.summary'), labels: [], enabled: true, createdAt: now - 20 * 86400000 },
      { id: 'r-5xx', name: t('alerts.demo.rules.errors5xx.name'), query: 'sum by (service, project) (rate(http_requests_total{code=~"5.."}[5m])) / sum by (service, project) (rate(http_requests_total[5m])) * 100', op: '>', threshold: 3, for: 300000, severity: 'critical', summary: tplText('alerts.demo.rules.errors5xx.summary'), labels: [{ key: 'team', value: 'payments' }], enabled: true, createdAt: now - 9 * 86400000 },
      { id: 'r-mem', name: t('alerts.demo.rules.mem.name'), query: 'container_memory_rss_bytes / container_memory_limit_bytes * 100', op: '>', threshold: 95, for: 120000, severity: 'warning', summary: tplText('alerts.demo.rules.mem.summary'), labels: [], enabled: true, createdAt: now - 15 * 86400000 },
      { id: 'r-cpu', name: t('alerts.demo.rules.cpu.name'), query: 'host_cpu_usage_percent', op: '>', threshold: 90, for: 600000, severity: 'warning', summary: 'CPU {{host}} — {{value}}', labels: [], enabled: true, createdAt: now - 60 * 86400000 },
      { id: 'r-temp', name: t('alerts.demo.rules.temp.name'), query: 'host_temperature_celsius', op: '>', threshold: 80, for: 300000, severity: 'warning', summary: '{{host}}: {{value}}', labels: [], enabled: false, createdAt: now - 60 * 86400000 },
      { id: 'r-check', name: t('alerts.demo.rules.check.name'), query: 'probe_success', op: '==', threshold: 0, for: 0, severity: 'critical', summary: tplText('alerts.demo.rules.check.summary'), labels: [], enabled: true, createdAt: now - 60 * 86400000 },
      { id: 'r-cert', name: t('alerts.demo.rules.cert.name'), query: 'probe_ssl_cert_left_days', op: '<', threshold: 14, for: 0, severity: 'warning', summary: tplText('alerts.demo.rules.cert.summary'), labels: [], enabled: true, createdAt: now - 60 * 86400000 },
    ], { partial: ['r-disk', 'r-agent', 'r-health', 'r-check', 'r-cert'], min: ['r-agent', 'r-check'], empty: ['r-check', 'r-cert'] }),
    silences: only([
      { id: 's-office', matchers: [m('host', 'rpi-gw')], startsAt: now - 30 * 60000, endsAt: now + 2 * 3600000, comment: t('alerts.demo.silences.office'), author: ME, createdAt: now - 30 * 60000 },
      { id: 's-old', matchers: [m('alertname', t('alerts.demo.rules.cpu.name')), m('host', 'worker-01')], startsAt: now - 2 * 86400000, endsAt: now - 86400000, comment: t('alerts.demo.silences.reindex'), author: ANNA, createdAt: now - 2 * 86400000 },
    ], { partial: [], min: [], empty: [] }),
    channels: only([
      { id: 'telegram', type: 'telegram', name: t('notifications.demo.channels.telegram'), config: { token: '7012345678:AAH…', chat: '#on-call' }, enabled: true, createdAt: now - 90 * 86400000 },
      { id: 'slack', type: 'slack', name: t('notifications.demo.channels.slack'), config: { url: 'https://hooks.slack.com/services/T0/B0/xyz', channel: '#infra-alerts' }, enabled: true, createdAt: now - 90 * 86400000 },
      { id: 'discord', type: 'discord', name: t('notifications.demo.channels.discord'), config: { url: 'https://discord.com/api/webhooks/1/abc', channel: '#ops' }, enabled: true, createdAt: now - 30 * 86400000, failing: t('notifications.demo.discordFailing') },
      { id: 'webhook', type: 'incidentio', name: 'incident.io', config: { source: '01HXYZ7K', token: 'inc_…' }, enabled: true, createdAt: now - 45 * 86400000 },
      { id: 'email', type: 'email', name: t('notifications.demo.channels.email'), config: { to: 'sre@kazami.local' }, enabled: false, createdAt: now - 45 * 86400000 },
    ], { partial: ['telegram', 'slack'], min: ['telegram'], empty: [] }),
    routes: only([
      { id: 'rt-crit', name: t('notifications.demo.routes.crit'), matchers: [m('severity', 'critical')], channels: ['webhook'], continue: true, groupBy: ['alertname'], wait: 30000, repeat: 3600000, enabled: true },
      { id: 'rt-prod-crit', name: t('notifications.demo.routes.prodCrit'), matchers: [m('severity', 'critical'), m('project', 'prod')], channels: ['telegram'], continue: true, groupBy: ['alertname', 'host'], wait: 10000, repeat: 1800000, enabled: true },
      { id: 'rt-prod', name: t('notifications.demo.routes.prod'), matchers: [m('project', 'prod')], channels: ['slack'], continue: false, groupBy: ['alertname', 'host'], wait: 30000, repeat: 14400000, enabled: true },
      { id: 'rt-stage', name: t('notifications.demo.routes.stage'), matchers: [m('project', 'stage')], channels: ['discord'], continue: false, groupBy: ['alertname'], wait: 60000, repeat: 43200000, enabled: true },
    ], { partial: ['rt-prod'], min: [], empty: [] }),
    defaultRoute: { id: 'default', name: t('notifications.demo.routes.default'), matchers: [], channels: byAmount(['slack'], { min: ['telegram'], empty: [] }), continue: false, groupBy: ['alertname'], wait: 30000, repeat: 14400000 },
    acks: {},
    // manual events: acknowledgements, silences, channel tests
    events: only([
      { id: 'e-seed-discord', ts: now - 6 * 60000, type: 'test', channelId: 'discord', labels: { alertname: t('notifications.demo.testAlert'), severity: 'info' }, result: { status: 'error', error: t('notifications.demo.discordFailing') }, by: ANNA },
    ], { partial: [], min: [], empty: [] }),
  }
}

// ——— Storage ———
const KEY = amountKey('kazami:alerting:v4')

// Demo strings are saved in localStorage in the language used at the first
// run. After a language change we translate them: a string that exactly matches a demo text
// in any language is replaced with the text in the current one. Texts changed by people are left alone.
// The rule name is also the alertname label in silence conditions: it is translated there too.
const DEMO_NS = ['alerts.demo', 'notifications.demo']
function demoKeys(obj, prefix, out = []) {
  for (const [k, v] of Object.entries(obj ?? {})) {
    if (v && typeof v === 'object') demoKeys(v, `${prefix}.${k}`, out)
    else out.push(`${prefix}.${k}`)
  }
  return out
}
function relocalize(saved) {
  const ru = i18n.global.getLocaleMessage('ru')
  const keys = DEMO_NS.flatMap((ns) => demoKeys(ns.split('.').reduce((o, k) => o?.[k], ru), ns))
  const map = new Map()
  for (const key of keys) {
    const current = tplText(key)
    for (const { value } of LOCALES) {
      const text = tplText(key, { locale: value })
      if (text !== current) map.set(text, current)
    }
  }
  const walk = (o) => {
    for (const k of Object.keys(o)) {
      const v = o[k]
      if (typeof v === 'string') {
        if (map.has(v)) o[k] = map.get(v)
      } else if (v && typeof v === 'object') walk(v)
    }
    return o
  }
  return walk(saved)
}

function load() {
  try {
    const raw = window.localStorage.getItem(KEY)
    if (raw) return { ...seeds(), ...relocalize(JSON.parse(raw)) }
  } catch {
    /* start from the initial settings */
  }
  return seeds()
}
const state = reactive(load())
watch(
  () => state,
  (s) => {
    try {
      window.localStorage.setItem(KEY, JSON.stringify(s))
    } catch {
      /* not saved: lasts until reload */
    }
  },
  { deep: true },
)

// Check rules live together with checks: if checks are off on the hub, there are no rules either
const OF_CHECKS = ['r-check', 'r-cert']
const settings = useSettings().state
const rules = computed(() => (settings.data.checks === false ? state.rules.filter((r) => !OF_CHECKS.includes(r.id)) : state.rules))
const shown = Object.defineProperties({}, Object.fromEntries(Object.keys(state).map((k) => [k, { enumerable: true, get: () => (k === 'rules' ? rules.value : state[k]), set: (v) => (state[k] = v) }])))

let seq = 0
const uid = (p) => `${p}${Date.now().toString(36)}${(++seq).toString(36)}`
const removeById = (list, id) => {
  const i = list.findIndex((x) => x.id === id)
  if (i >= 0) list.splice(i, 1)
}
const pushEvent = (e) => state.events.unshift({ id: uid('e'), ts: Date.now(), ...e })

// Past incidents over a week, so that the history and the log are not empty.
// Events inside the chart window are computed from metrics, these are earlier than it.
const PAST = [
  // [hours ago, duration in minutes, rule, labels]
  [9, 14, 'r-cpu', { host: 'worker-01', project: 'prod' }],
  [13, 6, 'r-restart', { host: 'web-02', container: 'nginx', project: 'prod' }],
  [20, 38, 'r-5xx', { service: 'checkout', project: 'prod' }],
  [27, 3, 'r-agent', { host: 'stg-db-01', project: 'stage' }],
  [31, 52, 'r-disk', { host: 'api-01', mount: '/var/lib/docker', project: 'prod' }],
  [46, 11, 'r-health', { host: 'stg-app-01', container: 'billing-api', project: 'stage' }],
  [53, 7, 'r-mem', { host: 'worker-01', container: 'queue-consumer', project: 'prod' }],
  [70, 24, 'r-cpu', { host: 'db-01', project: 'prod' }],
  [95, 4, 'r-agent', { host: 'rpi-gw', project: 'edge' }],
  [118, 19, 'r-5xx', { service: 'payments', project: 'prod' }],
  [141, 9, 'r-restart', { host: 'worker-01', container: 'queue-consumer', project: 'prod' }],
]
function pastEvents(windowStart) {
  const hour = Math.floor(Date.now() / 3600000) * 3600000
  return PAST.flatMap(([ago, mins, ruleId, labels], i) => {
    const rule = state.rules.find((r) => r.id === ruleId)
    if (!rule || (labels.host ? !HOSTS.some((h) => h.id === labels.host) : !SOURCES.length)) return []
    const ts = hour - ago * 3600000 + ((i * 7) % 50) * 60000
    if (ts + mins * 60000 >= windowStart) return []
    const full = { ...labels, alertname: rule.name, severity: rule.severity }
    const key = `${ruleId}:past${i}`
    const ev = [
      { id: `${key}@f`, ts, type: 'fired', ruleId, key, labels: full, rule },
      { id: `${key}@r`, ts: ts + mins * 60000, type: 'resolved', ruleId, key, labels: full, rule },
    ]
    // Sometimes someone acknowledged it
    if (mins > 10) ev.push({ id: `${key}@a`, ts: ts + 4 * 60000, type: 'acked', key, labels: full, by: i % 2 ? ANNA : ME })
    return ev
  })
}

/** Why the container crashed: on the hub the agent and the cluster tell this */
const CAUSES = {
  'queue-consumer': { reason: 'oom', code: 0, detail: '', line: 'fatal error: runtime: out of memory' },
  mailer: { reason: 'exit', code: 1, detail: '', line: 'fatal: cannot start without SMTP transport' },
  'billing-api': { reason: 'health', code: 0, detail: 'Readiness probe failed: HTTP probe failed with statuscode: 503', line: '' },
}
const causeOf = (labels) => CAUSES[labels.container] ?? null

// ——— Computed ———
let derived = null
function build(tel) {
  const evaluation = computed(() => {
    void tel.state.anchor
    const store = metricStore(tel)
    const logs = logMatrix(tel)
    return Object.fromEntries(rules.value.map((r) => [r.id, !r.enabled ? null : isLogRule(r) ? runLogRule(r, logs) : isCountRule(r) ? runCountRule(r, logs) : evaluateRule(r, store)]))
  })

  // Active alerts with silences and acknowledgements taken into account
  const active = computed(() => {
    const now = Date.now()
    return rules.value
      .filter((r) => r.enabled)
      .flatMap((r) =>
        (evaluation.value[r.id]?.instances ?? []).map((inst) => {
          const sil = silenced(state.silences, inst.labels, now)
          const ack = state.acks[inst.key] ?? null
          const route = routeAlert(state.routes, state.defaultRoute, inst.labels)
          return { ...inst, rule: r, cause: isLogRule(r) || isCountRule(r) ? null : causeOf(inst.labels), silence: sil, ack, route, status: sil ? 'silenced' : ack ? 'acked' : inst.state }
        }),
      )
  })

  // History: rule transitions over the period + manual events
  const history = computed(() => {
    void tel.state.anchor
    const store = metricStore(tel)
    const auto = rules.value.filter((r) => r.enabled).flatMap((r) => (isLogRule(r) || isCountRule(r) ? evaluation.value[r.id].events : ruleHistory(r, store)).map((e) => ({ ...e, id: `${e.key}@${e.ts}`, rule: r })))
    return [...auto, ...pastEvents(store.times[0]), ...state.events].sort((a, b) => b.ts - a.ts).map((e) => ({ ...e, title: e.labels?.alertname ?? '' }))
  })

  // Delivery log: every firing and recovery goes along the routes
  const deliveries = computed(() => {
    const out = []
    for (const e of history.value) {
      if (e.type !== 'fired' && e.type !== 'resolved' && e.type !== 'test') continue
      const channels = e.type === 'test' ? [e.channelId] : routeAlert(state.routes, state.defaultRoute, e.labels).channels
      for (const cid of channels) {
        const ch = state.channels.find((c) => c.id === cid)
        if (!ch) continue
        if (e.type === 'resolved' && ch.sendResolved === false) continue
        const mutedBy = e.type !== 'test' && silenced(state.silences, e.labels, e.ts)
        const recent = Date.now() - e.ts < 40 * 60000
        let status = 'ok'
        let error = null
        if (!ch.enabled) status = 'skipped'
        else if (mutedBy) status = 'silenced'
        else if (e.type === 'test') ({ status, error } = e.result)
        else if (ch.failing && recent) {
          status = 'error'
          error = ch.failing
        }
        out.push({
          id: `${e.id ?? e.key}:${cid}`,
          ts: e.ts + (hash(`${e.key}${cid}`) % 4000),
          kind: e.type,
          channel: ch,
          title: e.title,
          labels: e.labels ?? {},
          more: 0,
          status,
          error,
          latencyMs: 120 + (hash(`${e.key}${cid}lat`) % 600),
        })
      }
    }
    return out.sort((a, b) => b.ts - a.ts)
  })

  // Channel state: last delivery and error
  const channelStatus = computed(() =>
    Object.fromEntries(
      state.channels.map((c) => {
        const last = deliveries.value.find((d) => d.channel.id === c.id && d.status !== 'silenced' && d.status !== 'skipped')
        const sent = deliveries.value.filter((d) => d.channel.id === c.id && d.status === 'ok').length
        const failed = deliveries.value.filter((d) => d.channel.id === c.id && d.status === 'error').length
        const silent = deliveries.value.filter((d) => d.channel.id === c.id && d.status === 'silenced').length
        return [c.id, { last, sent, failed, silenced: silent, ok: c.enabled && (!last || last.status === 'ok') }]
      }),
    ),
  )

  return { evaluation, active, history, deliveries, channelStatus }
}

export function useAlerting() {
  const tel = useTelemetry()
  derived ??= build(tel)

  return {
    state: shown,
    ...derived,
    ready: ref(true),
    notifyReady: ref(true),
    failed: ref(''),
    defaultLang: locale,

    // Everything is allowed in the demo
    canRule: () => true,
    canAct: () => true,
    canSilence: ref(true),
    canNotify: ref(true),
    seesNotify: ref(true),
    ruleScopes: computed(() => [{ value: null, label: t('alerts.rule.everywhere') }, ...PROJECTS.map((p) => ({ value: p.id, label: p.name }))]),

    projectOf: projectOfLabels,
    hostProject: (name) => HOSTS.find((h) => h.id === name)?.project ?? null,
    loadHints() {},
    valueHints: computed(() => ({
      host: HOSTS.map((h) => h.id),
      severity: ['critical', 'warning', 'info'],
      project: PROJECTS.map((p) => p.id),
      alertname: rules.value.map((r) => r.name),
    })),

    // Rules
    async saveRule(rule) {
      const i = state.rules.findIndex((r) => r.id === rule.id)
      if (i >= 0) state.rules.splice(i, 1, rule)
      else state.rules.unshift({ ...rule, id: rule.id ?? uid('r'), createdAt: Date.now() })
    },
    removeRule: async (id) => removeById(state.rules, id),
    toggleRule: async (r) => (r.enabled = !r.enabled),
    ruleChannels: (r) =>
      routeAlert(state.routes, state.defaultRoute, { alertname: r.name, severity: r.severity, ...(r.project && { project: r.project }), ...Object.fromEntries(r.labels.map((l) => [l.key, l.value])) }).channels,

    // Acknowledgement: "acknowledged"
    async ack(inst, comment = '') {
      state.acks[inst.key] = { by: ME, at: Date.now(), comment }
      pushEvent({ type: 'acked', key: inst.key, labels: inst.labels, by: ME, comment })
    },
    async unack(inst) {
      delete state.acks[inst.key]
      pushEvent({ type: 'unacked', key: inst.key, labels: inst.labels, by: ME })
    },

    // Silences
    async saveSilence(s) {
      const i = state.silences.findIndex((x) => x.id === s.id)
      if (i >= 0) state.silences.splice(i, 1, s)
      else {
        const created = { ...s, id: uid('s'), author: ME, createdAt: Date.now() }
        state.silences.unshift(created)
        pushEvent({ type: 'silenced', labels: Object.fromEntries(s.matchers.map((x) => [x.label, x.value])), by: ME, comment: s.comment })
      }
    },
    async expireSilence(s) {
      s.endsAt = Date.now()
      pushEvent({ type: 'unsilenced', labels: Object.fromEntries(s.matchers.map((x) => [x.label, x.value])), by: ME })
    },
    removeSilence: async (id) => removeById(state.silences, id),
    silenceActive,

    // Channels
    async saveChannel(c) {
      const i = state.channels.findIndex((x) => x.id === c.id)
      if (i >= 0) state.channels.splice(i, 1, c)
      else state.channels.push({ ...c, id: c.id ?? uid('c'), createdAt: Date.now() })
    },
    toggleChannel: async (c) => (c.enabled = !c.enabled),
    async removeChannel(id) {
      removeById(state.channels, id)
      for (const r of [...state.routes, state.defaultRoute]) r.channels = r.channels.filter((x) => x !== id)
    },
    /** Test send: in the demo, field validation and known failures */
    async testChannel(c) {
      await sleep(700)
      const type = channelType(c.type)
      const missing = type.fields.find((f) => f.required && !c.config?.[f.key]?.trim())
      const result = missing
        ? { status: 'error', error: t('notifications.missingField', { field: missing.label }) }
        : c.failing
          ? { status: 'error', error: c.failing }
          : { status: 'ok', error: null }
      if (state.channels.some((x) => x.id === c.id)) {
        pushEvent({ type: 'test', channelId: c.id, labels: { alertname: t('notifications.demo.testAlert'), severity: 'info' }, result, by: ME })
      }
      return result
    },

    // Routes
    async saveRoute(r) {
      if (r.id === 'default') return Object.assign(state.defaultRoute, r)
      const i = state.routes.findIndex((x) => x.id === r.id)
      if (i >= 0) state.routes.splice(i, 1, r)
      else state.routes.push({ ...r, id: uid('rt') })
    },
    removeRoute: async (id) => removeById(state.routes, id),
    async moveRoute(id, dir) {
      const i = state.routes.findIndex((r) => r.id === id)
      const j = i + dir
      if (i < 0 || j < 0 || j >= state.routes.length) return
      const [r] = state.routes.splice(i, 1)
      state.routes.splice(j, 0, r)
    },
  }
}

const PEOPLE = ['acked', 'unacked', 'silenced', 'unsilenced']
const pages = (items) => ({ items, next: ref(''), ready: ref(true), busy: ref(false), failed: ref(''), more: async () => {} })

/** History: { project, who } — who: people | alerts | ''; null — not needed yet */
export function useAlertHistory(filter = () => ({})) {
  const al = useAlerting()
  return pages(
    computed(() => {
      const { project, who } = filter() ?? {}
      return al.history.value
        .filter((e) => e.type !== 'test' && (!project || projectOfLabels(e.labels) === project) && (!who || (who === 'people') === PEOPLE.includes(e.type)))
        .slice(0, 300)
    }),
  )
}

/** Delivery log: { channel, status }; null — not needed yet */
export function useDeliveries(filter = () => ({})) {
  const al = useAlerting()
  return pages(
    computed(() => {
      const { channel, status } = filter() ?? {}
      return al.deliveries.value.filter((d) => (!channel || d.channel.id === channel) && (!status || d.status === status)).slice(0, 300)
    }),
  )
}

/** Alert details: query chart, timeline and sent notifications */
export function useAlertDetails(alert) {
  const tel = useTelemetry()
  const al = useAlerting()
  return {
    chart: computed(() => {
      const a = alert()
      const ev = a && al.evaluation.value[a.ruleId]
      if (!ev) return null
      const own = a.key.slice(a.ruleId.length + 1)
      const s = ev.query.find(({ labels: { __name__, ...base } }) => labelString(base) === own)
      return s ? { unit: ev.unit, values: s.values, times: ev.times ?? metricStore(tel).times, op: a.rule.op, threshold: Number(a.rule.threshold) } : null
    }),
    /** The count that a rule watches: { query, log, project } */
    count: computed(() => (alert() && isCountRule(alert().rule) ? alert().rule : null)),
    timeline: computed(() => al.history.value.filter((e) => e.key && e.key === alert()?.key).slice(0, 20)),
    deliveries: computed(() => (alert() ? al.deliveries.value.filter((d) => d.id.startsWith(`${alert().key}@`)).slice(0, 8) : [])),
  }
}

const PREVIEW = 3 * 3_600_000
/** What the rule sees now: query series, future alerts and how many times it would have fired */
export function useRulePreview(draft) {
  const tel = useTelemetry()
  return {
    busy: ref(false),
    result: computed(() => {
      const d = draft()
      if (!d?.query.trim()) return null
      void tel.state.anchor
      const store = metricStore(tel)
      const rule = { ...d, name: d.name || t('alerts.rule.newTitle') }
      const e = isCountRule(d) ? runCountRule(rule, logMatrix(tel), PREVIEW) : evaluateRule(rule, store)
      if (e.error) return { error: e.error, series: [], times: [], instances: [], total: 0, fired: 0 }
      // First the series that fire, then a few more for comparison
      const hot = new Set(e.instances.map((i) => i.key))
      const ranked = e.query
        .map(({ labels: { __name__, ...labels }, values }) => ({ labels, values, hot: hot.has(`${d.id}:${labelString(labels)}`) ? 1 : 0, last: values.findLast((v) => v != null) ?? -Infinity }))
        .sort((a, b) => b.hot - a.hot || b.last - a.last)
      return {
        error: '',
        unit: e.unit,
        series: ranked.slice(0, 8),
        times: e.times ?? store.times,
        instances: e.instances,
        total: e.instances.length,
        fired: (e.events ?? ruleHistory(d, store)).filter((x) => x.type === 'fired').length,
      }
    }),
  }
}

/** Which lines of the last hours would match a log rule */
export function useLogRulePreview(draft) {
  const tel = useTelemetry()
  return {
    busy: ref(false),
    result: computed(() => {
      const d = draft()
      if (!d?.log?.words.length) return null
      void tel.state.anchor
      const M = logMatrix(tel)
      const { lines } = linesOf(d, M, M.start, M.end, Infinity)
      const step = (M.end - M.start) / BUCKETS
      const counts = new Array(BUCKETS).fill(0)
      for (const l of lines) counts[Math.min(BUCKETS - 1, Math.floor((l.ts - M.start) / step))]++
      const search = (words) => `/${words.map(wordPattern).filter(Boolean).join('|')}/`
      return {
        error: '', total: lines.length, counts, times: counts.map((_, i) => M.start + i * step), lines: lines.slice(0, 5),
        query: [search(d.log.words), d.log.without.length && `-${search(d.log.without)}`].filter(Boolean).join(' '),
      }
    }),
  }
}

/** Through which routes and to which channels an alert with these labels will go */
export function useRouting(labels) {
  return computed(() => {
    const way = routeAlert(state.routes, state.defaultRoute, labels())
    return { routes: way.routes.map((r) => r.id), channels: way.channels }
  })
}
