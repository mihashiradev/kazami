import { computed, reactive, watch } from 'vue'
import { Hash, Mail, MessageCircle, Send, Siren, Webhook } from 'lucide-vue-next'
import { useTelemetry } from '@/composables/useTelemetry'
import { metricStore } from '@/data/metricsMock'
import { evaluateRule, routeAlert, ruleHistory, silenceActive, silenced, tplText } from '@/lib/alerting'
import { hash } from '@/lib/random'
import { LOCALES, i18n, t } from '@/i18n'

// Alerting: rules, silences, acknowledgements, channels and routes.
// Settings are stored in localStorage; active alerts and history
// are computed from metrics on the fly, as the hub will do.

export const ME = t('alerts.demo.me')
const ANNA = t('alerts.demo.anna')

// ——— Channel types ———
// fields — what needs to be filled in; secret — the field is hidden when shown
export const CHANNEL_TYPES = [
  {
    type: 'telegram',
    label: 'Telegram',
    icon: Send,
    color: '#2aa3d8',
    fields: [
      { key: 'token', label: t('notifications.field.botToken'), placeholder: '123456:ABC-DEF…', secret: true, required: true },
      { key: 'chat', label: t('notifications.field.chat'), placeholder: t('notifications.field.chatPlaceholder'), required: true },
    ],
    target: (c) => c.chat,
  },
  {
    type: 'slack',
    label: 'Slack',
    icon: Hash,
    color: '#8a63c9',
    fields: [
      { key: 'url', label: 'Incoming webhook URL', placeholder: 'https://hooks.slack.com/services/…', secret: true, required: true },
      { key: 'channel', label: t('notifications.field.channel'), placeholder: '#infra-alerts' },
    ],
    target: (c) => c.channel || 'webhook',
  },
  {
    type: 'discord',
    label: 'Discord',
    icon: MessageCircle,
    color: '#5865f2',
    fields: [
      { key: 'url', label: 'Webhook URL', placeholder: 'https://discord.com/api/webhooks/…', secret: true, required: true },
      { key: 'channel', label: t('notifications.field.channelLabel'), placeholder: '#ops' },
    ],
    target: (c) => c.channel || 'webhook',
  },
  {
    type: 'email',
    label: t('notifications.type.email'),
    icon: Mail,
    color: '#d4892a',
    fields: [{ key: 'to', label: t('notifications.field.to'), placeholder: 'oncall@company.ru, sre@company.ru', required: true }],
    target: (c) => c.to,
  },
  {
    type: 'webhook',
    label: 'Webhook',
    icon: Webhook,
    color: '#5a9a6b',
    fields: [
      { key: 'url', label: 'URL', placeholder: 'https://example.com/alerts', required: true },
      { key: 'secret', label: t('notifications.field.signSecret'), placeholder: t('notifications.optional'), secret: true },
    ],
    target: (c) => {
      try {
        return new URL(c.url).host
      } catch {
        return c.url
      }
    },
  },
  {
    type: 'pagerduty',
    label: 'PagerDuty',
    icon: Siren,
    color: '#3f9a62',
    fields: [{ key: 'key', label: 'Integration key', placeholder: 'R0123…', secret: true, required: true }],
    target: () => 'Events API v2',
  },
]
export const channelType = (type) => CHANNEL_TYPES.find((c) => c.type === type) ?? CHANNEL_TYPES[0]

// ——— Initial settings ———
const m = (label, value, op = '=') => ({ label, op, value })

function seeds() {
  const now = Date.now()
  return {
    rules: [
      { id: 'r-disk', name: t('alerts.demo.rules.disk.name'), query: 'host_disk_usage_percent{mount="/"}', op: '>', threshold: 90, for: 300000, severity: 'critical', summary: tplText('alerts.demo.rules.disk.summary'), labels: [], enabled: true, createdAt: now - 40 * 86400000 },
      { id: 'r-restart', name: t('alerts.demo.rules.restart.name'), query: 'increase(container_restarts_total[15m])', op: '>', threshold: 2, for: 60000, severity: 'warning', summary: tplText('alerts.demo.rules.restart.summary'), labels: [], enabled: true, createdAt: now - 40 * 86400000 },
      { id: 'r-agent', name: t('alerts.demo.rules.agent.name'), query: 'host_up', op: '==', threshold: 0, for: 120000, severity: 'critical', summary: tplText('alerts.demo.rules.agent.summary'), labels: [], enabled: true, createdAt: now - 60 * 86400000 },
      { id: 'r-health', name: t('alerts.demo.rules.health.name'), query: 'container_health_ok', op: '==', threshold: 0, for: 300000, severity: 'warning', summary: tplText('alerts.demo.rules.health.summary'), labels: [], enabled: true, createdAt: now - 20 * 86400000 },
      { id: 'r-5xx', name: t('alerts.demo.rules.errors5xx.name'), query: 'sum by (service, project) (rate(http_requests_total{code=~"5.."}[5m])) / sum by (service, project) (rate(http_requests_total[5m])) * 100', op: '>', threshold: 3, for: 300000, severity: 'critical', summary: tplText('alerts.demo.rules.errors5xx.summary'), labels: [{ key: 'team', value: 'payments' }], enabled: true, createdAt: now - 9 * 86400000 },
      { id: 'r-mem', name: t('alerts.demo.rules.mem.name'), query: 'container_memory_rss_bytes / container_memory_limit_bytes * 100', op: '>', threshold: 95, for: 120000, severity: 'warning', summary: tplText('alerts.demo.rules.mem.summary'), labels: [], enabled: true, createdAt: now - 15 * 86400000 },
      { id: 'r-cpu', name: t('alerts.demo.rules.cpu.name'), query: 'host_cpu_usage_percent', op: '>', threshold: 90, for: 600000, severity: 'warning', summary: 'CPU {{host}} — {{value}}', labels: [], enabled: true, createdAt: now - 60 * 86400000 },
      { id: 'r-temp', name: t('alerts.demo.rules.temp.name'), query: 'host_temperature_celsius', op: '>', threshold: 80, for: 300000, severity: 'warning', summary: '{{host}}: {{value}}', labels: [], enabled: false, createdAt: now - 60 * 86400000 },
    ],
    silences: [
      { id: 's-office', matchers: [m('host', 'rpi-gw')], startsAt: now - 30 * 60000, endsAt: now + 2 * 3600000, comment: t('alerts.demo.silences.office'), author: ME, createdAt: now - 30 * 60000 },
      { id: 's-old', matchers: [m('alertname', t('alerts.demo.rules.cpu.name')), m('host', 'worker-01')], startsAt: now - 2 * 86400000, endsAt: now - 86400000, comment: t('alerts.demo.silences.reindex'), author: ANNA, createdAt: now - 2 * 86400000 },
    ],
    channels: [
      { id: 'telegram', type: 'telegram', name: t('notifications.demo.channels.telegram'), config: { token: '7012345678:AAH…', chat: '#on-call' }, enabled: true, createdAt: now - 90 * 86400000 },
      { id: 'slack', type: 'slack', name: t('notifications.demo.channels.slack'), config: { url: 'https://hooks.slack.com/services/T0/B0/xyz', channel: '#infra-alerts' }, enabled: true, createdAt: now - 90 * 86400000 },
      { id: 'discord', type: 'discord', name: t('notifications.demo.channels.discord'), config: { url: 'https://discord.com/api/webhooks/1/abc', channel: '#ops' }, enabled: true, createdAt: now - 30 * 86400000, failing: t('notifications.demo.discordFailing') },
      { id: 'webhook', type: 'webhook', name: 'incident.io', config: { url: 'https://api.incident.io/v2/alert_events/http/abc', secret: 'whsec_…' }, enabled: true, createdAt: now - 45 * 86400000 },
      { id: 'email', type: 'email', name: t('notifications.demo.channels.email'), config: { to: 'sre@kazami.local' }, enabled: false, createdAt: now - 45 * 86400000 },
    ],
    routes: [
      { id: 'rt-crit', name: t('notifications.demo.routes.crit'), matchers: [m('severity', 'critical')], channels: ['webhook'], continue: true, groupBy: ['alertname'], groupWait: '30s', repeat: '1h', enabled: true },
      { id: 'rt-prod-crit', name: t('notifications.demo.routes.prodCrit'), matchers: [m('severity', 'critical'), m('project', 'prod')], channels: ['telegram'], continue: true, groupBy: ['alertname', 'host'], groupWait: '10s', repeat: '30m', enabled: true },
      { id: 'rt-prod', name: t('notifications.demo.routes.prod'), matchers: [m('project', 'prod')], channels: ['slack'], continue: false, groupBy: ['alertname', 'host'], groupWait: '30s', repeat: '4h', enabled: true },
      { id: 'rt-stage', name: t('notifications.demo.routes.stage'), matchers: [m('project', 'stage')], channels: ['discord'], continue: false, groupBy: ['alertname'], groupWait: '1m', repeat: '12h', enabled: true },
    ],
    defaultRoute: { id: 'default', name: t('notifications.demo.routes.default'), matchers: [], channels: ['slack'], continue: false, groupBy: ['alertname'], groupWait: '30s', repeat: '4h' },
    acks: {},
    // manual events: acknowledgements, silences, channel tests
    events: [
      { id: 'e-seed-discord', ts: now - 6 * 60000, type: 'test', channelId: 'discord', labels: { alertname: t('notifications.demo.testAlert'), severity: 'info' }, result: { status: 'error', error: t('notifications.demo.discordFailing') }, by: ANNA },
    ],
  }
}

// ——— Storage ———
const KEY = 'kazami:alerting:v1'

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
    if (!rule) return []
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

// ——— Computed ———
let derived = null
function build(tel) {
  const evaluation = computed(() => {
    void tel.state.anchor
    const store = metricStore(tel)
    return Object.fromEntries(state.rules.map((r) => [r.id, r.enabled ? evaluateRule(r, store) : null]))
  })

  // Active alerts with silences and acknowledgements taken into account
  const active = computed(() => {
    const now = Date.now()
    return state.rules
      .filter((r) => r.enabled)
      .flatMap((r) =>
        (evaluation.value[r.id]?.instances ?? []).map((inst) => {
          const sil = silenced(state.silences, inst.labels, now)
          const ack = state.acks[inst.key] ?? null
          const route = routeAlert(state.routes, state.defaultRoute, inst.labels)
          return { ...inst, rule: r, silence: sil, ack, route, status: sil ? 'silenced' : ack ? 'acked' : inst.state }
        }),
      )
  })

  // History: rule transitions over the period + manual events
  const history = computed(() => {
    void tel.state.anchor
    const store = metricStore(tel)
    const auto = state.rules.filter((r) => r.enabled).flatMap((r) => ruleHistory(r, store).map((e) => ({ ...e, id: `${e.key}@${e.ts}`, rule: r })))
    return [...auto, ...pastEvents(store.times[0]), ...state.events].sort((a, b) => b.ts - a.ts)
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
          labels: e.labels ?? {},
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
        return [c.id, { last, sent, failed, ok: c.enabled && (!last || last.status === 'ok') }]
      }),
    ),
  )

  return { evaluation, active, history, deliveries, channelStatus }
}

export function useAlerting() {
  const tel = useTelemetry()
  derived ??= build(tel)

  return {
    state,
    ...derived,

    // Rules
    saveRule(rule) {
      const i = state.rules.findIndex((r) => r.id === rule.id)
      if (i >= 0) state.rules.splice(i, 1, rule)
      else state.rules.unshift({ ...rule, id: rule.id ?? uid('r'), createdAt: Date.now() })
    },
    removeRule: (id) => removeById(state.rules, id),
    toggleRule: (r) => (r.enabled = !r.enabled),
    newRuleId: () => uid('r'),

    // Acknowledgement: "acknowledged"
    ack(inst, comment = '') {
      state.acks[inst.key] = { by: ME, at: Date.now(), comment }
      pushEvent({ type: 'acked', key: inst.key, labels: inst.labels, by: ME, comment })
    },
    unack(inst) {
      delete state.acks[inst.key]
      pushEvent({ type: 'unacked', key: inst.key, labels: inst.labels, by: ME })
    },

    // Silences
    saveSilence(s) {
      const i = state.silences.findIndex((x) => x.id === s.id)
      if (i >= 0) state.silences.splice(i, 1, s)
      else {
        const created = { ...s, id: uid('s'), author: ME, createdAt: Date.now() }
        state.silences.unshift(created)
        pushEvent({ type: 'silenced', labels: Object.fromEntries(s.matchers.map((x) => [x.label, x.value])), by: ME, comment: s.comment })
      }
    },
    expireSilence(s) {
      s.endsAt = Date.now()
      pushEvent({ type: 'unsilenced', labels: Object.fromEntries(s.matchers.map((x) => [x.label, x.value])), by: ME })
    },
    removeSilence: (id) => removeById(state.silences, id),
    silenceActive,

    // Channels
    saveChannel(c) {
      const i = state.channels.findIndex((x) => x.id === c.id)
      if (i >= 0) state.channels.splice(i, 1, c)
      else state.channels.push({ ...c, id: c.id ?? uid('c'), createdAt: Date.now() })
    },
    removeChannel(id) {
      removeById(state.channels, id)
      for (const r of [...state.routes, state.defaultRoute]) r.channels = r.channels.filter((x) => x !== id)
    },
    /** Test send: in the demo, field validation and known failures */
    testChannel(c) {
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
    saveRoute(r) {
      if (r.id === 'default') return Object.assign(state.defaultRoute, r)
      const i = state.routes.findIndex((x) => x.id === r.id)
      if (i >= 0) state.routes.splice(i, 1, r)
      else state.routes.push({ ...r, id: uid('rt') })
    },
    removeRoute: (id) => removeById(state.routes, id),
    moveRoute(id, dir) {
      const i = state.routes.findIndex((r) => r.id === id)
      const j = i + dir
      if (i < 0 || j < 0 || j >= state.routes.length) return
      const [r] = state.routes.splice(i, 1)
      state.routes.splice(j, 0, r)
    },
    route: (labels) => routeAlert(state.routes, state.defaultRoute, labels),

    resetToSeeds() {
      Object.assign(state, seeds())
    },
  }
}
