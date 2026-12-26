// @ts-check
import { computed, onScopeDispose, reactive, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { alertList, mayAnywhere, mayIn } from './alertList'
import { useAuth } from './auth'
import { hosts, loadHosts } from './fleet'
import { useList, usePages } from './list'
import { lineOf } from './logs'
import { onChange } from './live'
import { useProjects } from './projects'
import { useTimeRange } from '@/composables/useTimeRange'
import { silenceActive, valueText } from '@/lib/alerting'
import { secretField } from '@/lib/channels'
import { locale, t } from '@/i18n'

// Alerts and notifications of the hub: rules, silences, acknowledgements, channels, routes, history and log
const auth = useAuth()
const { projects } = useProjects()
const time = useTimeRange()
const params = () => ({ org: auth.org.value?.slug ?? '' })
const at = (id) => ({ ...params(), id })
const ms = (iso) => (iso ? Date.parse(iso) : null)

const BUILT_IN = 'hub-'
/** The hub's own rules: their names and texts are in the interface language */
export const builtIn = (rule, what) => (rule.startsWith(BUILT_IN) ? t(`alerts.builtin.${rule.slice(BUILT_IN.length)}.${what}`) : null)

// ——— Lists ———
const read = async (/** @type {any} */ path, org) => (await /** @type {any} */ (api)('get', path, { params: { org } })).items
const seesNotify = () => auth.allowed('notifications')
export const ruleList = useList(['alerts'], async (org) => (mayAnywhere('alerts', 'read') ? read('/orgs/{org}/alert-rules', org) : []))
const silenceList = useList(['alerts'], async (org) => (mayAnywhere('incidents', 'read') ? read('/orgs/{org}/silences', org) : []))
export const channelList = useList(['notifications'], async (org) => (seesNotify() ? read('/orgs/{org}/channels', org) : []))
const routeList = useList(['notifications'], async (org) => (seesNotify() ? read('/orgs/{org}/routes', org) : []))
const lists = [alertList, ruleList, silenceList, channelList, routeList]

const ruleOf = (r) => ({
  ...r,
  alertname: r.name,
  name: builtIn(r.id, 'name') ?? r.name,
  summary: builtIn(r.id, 'summary') ?? r.summary,
  for: r.forMs,
  error: r.lastError,
})
const routeOf = (r) => ({ ...r, name: r.id === 'default' ? t('notifications.view.default') : r.name, wait: r.waitMs, repeat: r.repeatMs })

const rules = computed(() => ruleList.items.value.map(ruleOf))
const silences = computed(() => silenceList.items.value.map((s) => ({ ...s, startsAt: ms(s.startsAt), endsAt: ms(s.endsAt), createdAt: ms(s.createdAt) })))
const allRoutes = computed(() => routeList.items.value.map(routeOf))
const NO_DEFAULT = { id: 'default', name: t('notifications.view.default'), matchers: [], channels: [], continue: false, groupBy: ['alertname'], wait: 30_000, repeat: 4 * 3_600_000, enabled: true }
const state = reactive({
  rules,
  silences,
  channels: computed(() => channelList.items.value),
  routes: computed(() => allRoutes.value.filter((r) => r.id !== 'default')),
  defaultRoute: computed(() => allRoutes.value.find((r) => r.id === 'default') ?? NO_DEFAULT),
})

/** @param {any} a */
function alertOf(a) {
  const known = rules.value.find((r) => r.id === a.rule)
  return {
    key: a.id,
    ruleId: a.rule,
    // A project member cannot see an organization-wide rule: what the alert has is enough
    rule: known ?? { id: a.rule, name: builtIn(a.rule, 'name') ?? a.name, severity: a.severity, summary: builtIn(a.rule, 'summary') ?? a.summary, builtIn: a.rule.startsWith(BUILT_IN), labels: [], hidden: true },
    labels: a.labels,
    project: a.project,
    value: a.value,
    valueText: a.rule.startsWith(BUILT_IN) && a.unit === 'none' ? '' : valueText(a.value, a.unit),
    state: a.state,
    status: a.status,
    since: ms(a.since),
    firedAt: ms(a.firedAt) ?? ms(a.since),
    ack: a.ack && { by: a.ack.by, at: ms(a.ack.at), comment: a.ack.note },
    line: a.line,
    cause: a.cause,
    silence: a.silence && (silences.value.find((s) => s.id === a.silence) ?? { id: a.silence, endsAt: null, comment: '', author: '' }),
    route: { channels: a.channels },
  }
}
const active = computed(() => alertList.items.value.map(alertOf))

const channelStatus = computed(() =>
  Object.fromEntries(
    channelList.items.value.map((c) => {
      const last = c.lastAt ? { status: c.lastError ? 'error' : 'ok', error: c.lastError, ts: ms(c.lastAt) } : null
      return [c.id, { last, sent: c.sent, failed: c.failed, silenced: c.silenced, ok: c.enabled && !c.lastError }]
    }),
  ),
)

const titleOf = (rule, labels) => builtIn(rule, 'name') ?? labels.alertname ?? ''
const eventOf = (e) => ({
  id: e.id, ts: ms(e.at), type: e.kind, key: e.alert, ruleId: e.rule, title: titleOf(e.rule, e.labels), labels: e.labels, by: e.by, comment: e.note,
})
const GONE = { type: 'webhook', name: t('notifications.view.deletedChannel'), enabled: false }
const deliveryOf = (d) => ({
  id: d.id, ts: ms(d.at), kind: d.kind, channelId: d.channel, title: titleOf(d.alerts[0]?.rule ?? '', d.alerts[0]?.labels ?? {}), labels: d.alerts[0]?.labels ?? {},
  more: Math.max(0, d.alerts.length - 1), status: d.status, error: d.error, latencyMs: d.latencyMs, nextAt: ms(d.nextAt),
})
const withChannel = (d) => ({ ...d, channel: channelList.items.value.find((c) => c.id === d.channelId) ?? GONE })

// Host names for hints in conditions
let hinted = ''
function loadHints() {
  const slug = params().org
  if (hinted === slug || !mayAnywhere('hosts', 'read')) return
  hinted = slug
  loadHosts()
}

// ——— Changes: the list is reread right after each one ———
const alertsChanged = () => Promise.all([alertList.read(), ruleList.read(), silenceList.read()])
const notifyChanged = () => Promise.all([channelList.read(), routeList.read(), ruleList.read()])
const save = async (request, changed) => {
  const res = await request
  await changed()
  return res
}

/** A channel from the form: the secret goes in a separate field and only if it was entered */
function channelBody(c) {
  const key = secretField(c.type) ?? '' // mail has no secret
  const { [key]: secret, ...config } = c.config
  return { type: c.type, config, lang: c.lang, ...(secret?.trim() && { secret }) }
}
/** A secret error comes under a common name, while the form field has its own */
const fieldsOf = (type) => (e) => {
  if (e.fields?.secret) e.fields = { ...e.fields, [secretField(type) ?? '']: e.fields.secret }
  throw e
}

export function useAlerting() {
  for (const l of lists) l.use()
  return {
    state,
    active,
    channelStatus,
    ready: computed(() => alertList.ready.value && ruleList.ready.value),
    notifyReady: channelList.ready,
    failed: computed(() => lists.map((l) => l.failed.value).find(Boolean) ?? ''),
    defaultLang: locale,

    // Rights
    canRule: (project = null) => mayIn('alerts', project, 'write'),
    canAct: (project = null) => mayIn('incidents', project, 'write'),
    canSilence: computed(() => mayAnywhere('incidents', 'write')),
    canNotify: computed(() => auth.allowed('notifications', 'write')),
    seesNotify: computed(seesNotify),
    /** Where a rule can be created: projects and the whole organization */
    ruleScopes: computed(() => [
      ...(mayIn('alerts', null, 'write') ? [{ value: null, label: t('alerts.rule.everywhere') }] : []),
      ...projects.value.filter((p) => mayIn('alerts', p.id, 'write')).map((p) => ({ value: p.id, label: p.name })),
    ]),

    projectOf: (labels) => labels.project ?? null,
    hostProject: (name) => hosts.value.find((h) => h.name === name)?.project ?? null,
    loadHints,
    valueHints: computed(() => ({
      host: hosts.value.map((h) => h.name),
      severity: ['critical', 'warning', 'info'],
      project: projects.value.map((p) => p.id),
      alertname: [...new Set(rules.value.map((r) => r.alertname))],
    })),

    // Rules
    saveRule(r) {
      const body = {
        name: r.name, project: r.project ?? null, query: r.query, op: r.op, threshold: Number(r.threshold) || 0, forMs: r.for, severity: r.severity, summary: r.summary, labels: r.labels, enabled: r.enabled,
        kind: r.kind ?? 'metric', ...(['log', 'count'].includes(r.kind) && { log: r.log }),
      }
      return save(
        r.id ? api('put', '/orgs/{org}/alert-rules/{id}', { params: at(r.id), body, version: r.version }) : api('post', '/orgs/{org}/alert-rules', { params: params(), body }),
        alertsChanged,
      )
    },
    removeRule: (id) => save(api('delete', '/orgs/{org}/alert-rules/{id}', { params: at(id) }), alertsChanged),
    toggleRule(r) {
      return this.saveRule({ ...r, enabled: !r.enabled })
    },
    ruleChannels: (r) => r.channels,

    // Acknowledgement: "acknowledged"
    ack: (a, note = '') => save(api('post', '/orgs/{org}/alerts/{id}/ack', { params: at(a.key), body: { note } }), alertsChanged),
    unack: (a) => save(api('delete', '/orgs/{org}/alerts/{id}/ack', { params: at(a.key) }), alertsChanged),

    // Silences
    saveSilence(s) {
      const body = { matchers: s.matchers, startsAt: new Date(s.startsAt).toISOString(), endsAt: new Date(s.endsAt).toISOString(), comment: s.comment }
      return save(
        s.id ? api('put', '/orgs/{org}/silences/{id}', { params: at(s.id), body }) : api('post', '/orgs/{org}/silences', { params: params(), body }),
        alertsChanged,
      )
    },
    expireSilence: (s) => save(api('delete', '/orgs/{org}/silences/{id}', { params: at(s.id) }), alertsChanged),
    removeSilence: (id) => save(api('delete', '/orgs/{org}/silences/{id}', { params: at(id) }), alertsChanged),
    silenceActive,

    // Channels
    saveChannel(c) {
      const body = { ...channelBody(c), name: c.name, enabled: c.enabled, sendResolved: c.sendResolved }
      return save(
        c.id ? api('put', '/orgs/{org}/channels/{id}', { params: at(c.id), body, version: c.version }) : api('post', '/orgs/{org}/channels', { params: params(), body }),
        notifyChanged,
      ).catch(fieldsOf(c.type))
    },
    toggleChannel(c) {
      return this.saveChannel({ ...c, enabled: !c.enabled })
    },
    removeChannel: (id) => save(api('delete', '/orgs/{org}/channels/{id}', { params: at(id) }), notifyChanged),
    /** Test message: { status, error } */
    async testChannel(c) {
      const body = { ...channelBody(c), ...(c.id && { id: c.id }) }
      const res = await api('post', '/orgs/{org}/channels/test', { params: params(), body }).catch(fieldsOf(c.type))
      return { status: res.ok ? 'ok' : 'error', error: res.error }
    },

    // Routes
    saveRoute(r) {
      const body = {
        name: r.id === 'default' ? '' : r.name, matchers: r.matchers, channels: r.channels, continue: r.continue, groupBy: r.groupBy, waitMs: r.wait, repeatMs: r.repeat, enabled: r.enabled,
      }
      return save(
        r.id ? api('put', '/orgs/{org}/routes/{id}', { params: at(r.id), body, version: r.version }) : api('post', '/orgs/{org}/routes', { params: params(), body }),
        notifyChanged,
      )
    },
    removeRoute: (id) => save(api('delete', '/orgs/{org}/routes/{id}', { params: at(id) }), notifyChanged),
    moveRoute(id, dir) {
      const ids = state.routes.map((r) => r.id)
      const i = ids.indexOf(id)
      ids.splice(i, 1)
      ids.splice(i + dir, 0, id)
      return save(api('post', '/orgs/{org}/routes/reorder', { params: params(), body: { ids } }), notifyChanged)
    },
  }
}

const pageOf = (path, query, map) => async (cursor) => {
  const page = await /** @type {any} */ (api)('get', path, { params: params(), query: { ...query, cursor: cursor || undefined } })
  return { items: page.items.map(map), nextCursor: page.nextCursor }
}

/** History: { project, who } — who: people | alerts | ''; null — not needed yet */
export function useAlertHistory(filter = () => ({})) {
  return usePages(() => (filter() ? JSON.stringify(filter()) : ''), ['alerts'], (cursor) => pageOf('/orgs/{org}/alert-events', { limit: 200, ...filter() }, eventOf)(cursor))
}

/** Delivery log: { channel, status }; null — not needed yet */
export function useDeliveries(filter = () => ({})) {
  channelList.use()
  const pages = usePages(() => (seesNotify() && filter() ? JSON.stringify(filter()) : ''), ['notifications'], (cursor) =>
    pageOf('/orgs/{org}/deliveries', { limit: 100, ...filter() }, deliveryOf)(cursor))
  return { ...pages, items: computed(() => pages.items.value.map(withChannel)) }
}

/** Alert details: query chart, timeline and sent notifications */
export function useAlertDetails(alert) {
  const found = shallowRef(/** @type {any} */ (null))
  const sent = shallowRef(/** @type {any[]} */ ([]))
  let round = 0
  async function load() {
    const id = alert()?.key
    const mine = ++round
    if (!id) return
    try {
      const [d, log] = await Promise.all([
        api('get', '/orgs/{org}/alerts/{id}', { params: at(id) }),
        seesNotify() ? api('get', '/orgs/{org}/deliveries', { params: params(), query: { alert: id, limit: 8 } }) : { items: [] },
      ])
      if (mine !== round) return
      found.value = d
      sent.value = log.items.map(deliveryOf)
    } catch (e) {
      if (e.status !== 404) return // the alert has ended: the last thing there was stays on screen
    }
  }
  watch(() => alert()?.key, () => ((found.value = null), (sent.value = []), load()), { immediate: true })
  watch(() => time.state.now, load)
  onChange(['alerts', 'notifications'], load)
  onScopeDispose(() => round++)
  return {
    chart: computed(() => {
      const c = found.value?.chart
      if (!c) return null
      const from = Date.parse(c.from)
      return { unit: found.value.unit, values: c.values, times: c.values.map((_, i) => from + i * c.stepMs), op: found.value.op, threshold: found.value.threshold }
    }),
    /** The count that a rule watches: { query, log, project } */
    count: computed(() => (found.value?.kind === 'count' ? { query: found.value.query, log: found.value.log, project: alert()?.rule.project ?? null } : null)),
    timeline: computed(() => (found.value?.events ?? []).map(eventOf)),
    deliveries: computed(() => sent.value.map(withChannel)),
  }
}

const TYPING_MS = 600
/** Preview as you type: body() — what to ask, ask — how, failed — what to show on an error */
function usePreview(body, ask, failed) {
  const result = shallowRef(/** @type {any} */ (null))
  const busy = ref(false)
  let timer
  /** @type {AbortController | null} */
  let abort = null
  async function load(input) {
    abort?.abort()
    const { signal } = (abort = new AbortController())
    try {
      const found = await ask(input, signal)
      if (!signal.aborted) result.value = { error: '', ...found }
    } catch (e) {
      if (signal.aborted) return
      result.value = { ...failed, error: Object.values(e.fields ?? {})[0] ?? e.text ?? String(e), pos: e.position ?? null }
    }
    busy.value = false
  }
  watch(
    () => JSON.stringify(body()),
    (_, old) => {
      clearTimeout(timer)
      const input = body()
      if (!input) return void (abort?.abort(), (busy.value = false), (result.value = null))
      busy.value = true
      timer = setTimeout(() => load(input), old == null ? 0 : TYPING_MS)
    },
    { immediate: true },
  )
  onScopeDispose(() => (clearTimeout(timer), abort?.abort()))
  return { result, busy }
}

/** What the rule sees now: query series, future alerts and how many times it would have fired */
export function useRulePreview(draft) {
  return usePreview(
    () => {
      const d = draft()
      return d?.query.trim() ? { query: d.query, op: d.op, threshold: Number(d.threshold) || 0, forMs: d.for, ...(d.project && { project: d.project }), ...(d.kind === 'count' && { kind: d.kind, log: d.log }) } : null
    },
    async (body, signal) => {
      const p = await api('post', '/orgs/{org}/alert-rules/preview', { params: params(), body, signal })
      const from = Date.parse(p.from)
      return {
        unit: p.unit, total: p.total, fired: p.fired, series: p.series,
        times: Array.from({ length: p.series[0]?.values.length ?? 0 }, (_, i) => from + i * p.stepMs),
        instances: p.alerts.map((a) => ({ key: JSON.stringify(a.labels), labels: a.labels, state: a.state, valueText: valueText(a.value, p.unit) })),
      }
    },
    { series: [], times: [], instances: [], total: 0, fired: 0 },
  )
}

/** Which lines of the last hours would match a log rule */
export function useLogRulePreview(draft) {
  return usePreview(
    () => {
      const d = draft()
      return d?.log?.words.length ? { log: d.log, ...(d.project && { project: d.project }) } : null
    },
    async (body, signal) => {
      const p = await api('post', '/orgs/{org}/alert-rules/preview-logs', { params: params(), body, signal })
      const from = Date.parse(p.from)
      return { total: p.total, counts: p.counts, times: p.counts.map((_, i) => from + i * p.stepMs), lines: p.lines.map(lineOf), query: p.query }
    },
    { total: 0, counts: [], times: [], lines: [], query: '' },
  )
}

/** Through which routes and to which channels an alert with these labels will go */
export function useRouting(labels) {
  const way = shallowRef({ routes: /** @type {string[]} */ ([]), channels: /** @type {string[]} */ ([]) })
  let timer
  let round = 0
  watch(
    () => JSON.stringify([labels(), allRoutes.value.map((r) => [r.id, r.version])]),
    (_, old) => {
      clearTimeout(timer)
      if (!seesNotify()) return
      const mine = ++round
      timer = setTimeout(async () => {
        const found = await api('post', '/orgs/{org}/routes/simulate', { params: params(), body: { labels: labels() } }).catch(() => null)
        if (found && mine === round) way.value = found
      }, old == null ? 0 : 300)
    },
    { immediate: true },
  )
  onScopeDispose(() => (clearTimeout(timer), round++))
  return way
}
