// Stateless alerting logic: rules, evaluating them on metrics,
// firing history, silence and notification routing.
// The semantics are as in Prometheus/Alertmanager: a rule is PromQL with a condition;
// a series that meets the condition is an alert instance; pending while
// the condition has held for less than "for", then firing.
import { PromqlError, parse } from '@/lib/promql/parse'
import { evaluate } from '@/lib/promql/evaluate'
import { formatValue, labelString, unitFormat, unitOf } from '@/lib/promql/format'
import { peakOf } from '@/lib/chart'
import { choiceLink } from '@/lib/logCount'
import { t } from '@/i18n'

export const SEVERITIES = [
  { value: 'critical', label: t('alerts.severity.critical'), status: 'crit', tone: 'crit', color: 'var(--status-crit)' },
  { value: 'warning', label: t('alerts.severity.warning'), status: 'warn', tone: 'warn', color: 'var(--status-warn)' },
  { value: 'info', label: t('alerts.severity.info'), status: 'off', tone: 'muted', color: 'var(--color-slate-gray)' },
]
export const severityInfo = (v) => SEVERITIES.find((s) => s.value === v) ?? SEVERITIES[1]

export const OPS = ['>', '>=', '<', '<=', '==', '!=']

export const FOR_OPTIONS = [
  { value: 0, label: t('alerts.forNow') },
  ...[1, 2, 5, 10, 15, 30].map((n) => ({ value: n * 60000, label: t('format.min', { n }) })),
]
export const forLabel = (ms) => FOR_OPTIONS.find((o) => o.value === ms)?.label ?? t('format.min', { n: Math.round(ms / 60000) })

/** Over what time to count lines in log rules */
export const LOG_WINDOWS = [1, 5, 10, 15, 30, 60].map((n) => ({ value: n * 60000, label: t('format.min', { n }) }))
export const newLogCondition = () => ({ words: [], without: [], level: [], type: [], host: [], name: [], windowMs: 300_000 })
export const isLogRule = (rule) => rule.kind === 'log' && !!rule.log
/** A rule on a count over logs: number of lines, average, p95 over the last windowMs */
export const isCountRule = (rule) => rule.kind === 'count' && !!rule.log
/** In what units the threshold compares: the hub counts durations in seconds and sizes in bytes */
export const thresholdUnit = (unit) => (['seconds', 'bytes', 'percent'].includes(unit) ? t(`alerts.count.unit.${unit}`) : '')

/** "holds for 5 min" or "fires at once" */
export const holdText = (ms) => (ms ? t('alerts.holdsFor', { for: forLabel(ms) }) : t('alerts.fireNow'))

export const MATCH_OPS = ['=', '!=', '=~', '!~']

// Labels that the rule itself writes: routes and silence work by them
const RESERVED = ['alertname', 'severity']

// Route intervals
export const spanLabel = (ms) =>
  ms === 0 ? t('notifications.route.now') : ms < 60_000 ? t('notifications.route.sec', { n: ms / 1000 }) : ms < 3_600_000 ? t('format.min', { n: Math.round(ms / 60_000) }) : t('format.h', { n: Math.round(ms / 3_600_000) })
/** A list to choose from; a value that is not in it (it could be set through the API) is added */
export const spanOptions = (list, current) => [...new Set([...list, current])].sort((a, b) => a - b).map((value) => ({ value, label: spanLabel(value) }))
export const WAITS = [0, 10_000, 30_000, 60_000, 300_000]
export const REPEATS = [0.5, 1, 4, 12, 24].map((h) => h * 3_600_000)

/** Alert value with a unit: 93.4 % */
export function valueText(value, unit, maxAbs = Math.abs(value)) {
  const f = unitFormat(unit, maxAbs)
  return formatValue(value, f.scale === 1 && Number.isInteger(value) ? { ...f, decimals: 0 } : f)
}

/** The rule's resulting PromQL: query + condition */
export const ruleExpr = (rule) => (rule.op ? `${rule.query} ${rule.op} ${rule.threshold}` : rule.query)

/** The rule's condition in one line: a query or words */
export const ruleText = (rule) => (isLogRule(rule) ? rule.log.words.map((w) => `«${w}»`).join(' · ') : ruleExpr(rule))
/** When the rule fires: how many lines in what time, or how long the condition holds */
export const ruleWhen = (rule) =>
  isLogRule(rule) ? t('alerts.log.within', { n: rule.threshold, window: forLabel(rule.log.windowMs) }, Number(rule.threshold))
  : isCountRule(rule) ? [t('alerts.count.within', { window: forLabel(rule.log.windowMs) }), rule.for && holdText(rule.for)].filter(Boolean).join(', ')
  : holdText(rule.for)

/**
 * Link to the situation: logs around the line that made the alert fire, with that line open.
 * The hub puts the same links in notifications (internal/notify/message.go).
 */
const CAUSES = ['no_place', 'image', 'exit', 'oom', 'start', 'health', 'node']
/** Why it failed, in one phrase: "The program exited with an error, code 3". Empty — nobody knows */
export function causeText(cause) {
  if (!cause || (!CAUSES.includes(cause.reason) && !cause.detail)) return ''
  const why = t(`alerts.cause.${CAUSES.includes(cause.reason) ? cause.reason : 'other'}`)
  return [cause.code ? why + t('alerts.cause.code', { n: cause.code }) : why, cause.detail].filter(Boolean).join(': ')
}

export function situationLink(line) {
  const at = Date.parse(line.time)
  const { type, host, name, project } = line
  const query = { type, host, name, project, line: line.id, at: line.time, from: String(at - 10 * 60_000), to: String(at + 5 * 60_000) }
  return { path: '/logs', query: Object.fromEntries(Object.entries(query).filter(([, v]) => v)) }
}

/** Link to the count that fired the alert: from the start of the segment it counted. The same in notifications */
export function countLink({ query, log, project }, firedAt) {
  const { level, type, host, name, windowMs } = log
  return choiceLink({ query, level, type, host, name, project: project ? [project] : [] }, { from: String(firedAt - windowMs), to: String(firedAt + 5 * 60_000) })
}

/** Match of labels against a set of conditions (all must hold) */
export function matchLabels(matchers, labels) {
  return matchers.every((m) => {
    const v = labels[m.label] ?? ''
    if (m.op === '=') return v === m.value
    if (m.op === '!=') return v !== m.value
    try {
      const re = new RegExp(`^(?:${m.value})$`)
      return m.op === '=~' ? re.test(v) : !re.test(v)
    } catch {
      return false
    }
  })
}

export const matcherText = (m) => `${m.label}${m.op}"${m.value}"`

// Notification template placeholders for dictionaries: {host} in a message → {{host}} in the text
// (double curly braces cannot be written in vue-i18n syntax)
export const TPL_VARS = Object.fromEntries(['host', 'container', 'service', 'name', 'mount', 'value', 'check', 'target', 'from'].map((k) => [k, `{{${k}}}`]))
/** Text from the dictionary with placeholders {{host}}, {{value}}… */
export const tplText = (key, options) => (options ? t(key, TPL_VARS, options) : t(key, TPL_VARS))

/** {{host}}, {{value}} → values of a specific instance */
export function renderTemplate(tpl, labels, value) {
  return (tpl ?? '').replace(/\{\{\s*([\w:]+)\s*\}\}/g, (_, k) => (k === 'value' ? value : labels[k] ?? `{{${k}}}`))
}

/**
 * Evaluates a rule on the metrics store.
 * Returns instances (pending/firing), query series for the chart and the value format.
 */
export function evaluateRule(rule, store) {
  const out = { instances: [], query: [], unit: 'none', error: null }
  let condition
  let queryRes
  let queryAst
  try {
    queryAst = parse(rule.query)
    queryRes = evaluate(queryAst, store)
    condition = rule.op ? evaluate(parse(ruleExpr(rule)), store) : queryRes
  } catch (e) {
    out.error = e instanceof PromqlError ? e.message : t('alerts.evalFailed', { msg: e.message })
    return out
  }
  // A project rule sees only its own data
  const mine = (x) => !rule.project || x.labels.project === rule.project
  const series = (r) => (r.kind === 'scalar' ? [{ labels: {}, values: r.values }] : r.series.filter(mine))
  out.query = series(queryRes)
  const maxAbs = peakOf(out.query.map((s) => s.values), Math.abs)
  out.unit = unitOf(queryAst)

  const times = store.times
  const end = times.at(-1)
  for (const s of series(condition)) {
    const v = s.values
    if (v.at(-1) == null) continue
    let start = v.length - 1
    while (start > 0 && v[start - 1] != null) start--
    const activeFor = end - times[start]
    const { __name__, ...base } = s.labels
    const labels = { ...base, ...Object.fromEntries((rule.labels ?? []).map((l) => [l.key, l.value])), alertname: rule.name, severity: rule.severity }
    const value = v.at(-1)
    out.instances.push({
      key: `${rule.id}:${labelString(base)}`,
      ruleId: rule.id,
      labels,
      value,
      valueText: valueText(value, out.unit, maxAbs),
      state: activeFor >= (rule.for ?? 0) ? 'firing' : 'pending',
      since: times[start],
      firedAt: times[start] + (rule.for ?? 0),
      // Points where the condition held — to highlight on the chart
      values: v,
    })
  }
  return out
}

/** Firings and recoveries of a rule over the period: transitions that account for "for" */
export function ruleHistory(rule, store) {
  let condition
  try {
    condition = evaluate(parse(ruleExpr(rule)), store)
  } catch {
    return []
  }
  const times = store.times
  const events = []
  const list = condition.kind === 'scalar' ? [] : condition.series
  for (const s of list) {
    const { __name__, ...base } = s.labels
    const labels = { ...base, alertname: rule.name, severity: rule.severity }
    let start = null
    let fired = false
    s.values.forEach((v, i) => {
      if (v != null) {
        if (start == null) start = i
        if (!fired && times[i] - times[start] >= (rule.for ?? 0)) {
          fired = true
          events.push({ ts: times[i], type: 'fired', ruleId: rule.id, key: `${rule.id}:${labelString(base)}`, labels, value: v })
        }
      } else {
        if (fired) events.push({ ts: times[i], type: 'resolved', ruleId: rule.id, key: `${rule.id}:${labelString(base)}`, labels })
        start = null
        fired = false
      }
    })
  }
  return events
}

/**
 * Routing: routes are checked top to bottom, the first match
 * takes the alert; "Continue" lets it go further. If none matched —
 * the default route.
 */
export function routeAlert(routes, defaultRoute, labels) {
  const matched = []
  for (const r of routes) {
    if (r.enabled === false) continue
    if (!matchLabels(r.matchers, labels)) continue
    matched.push(r)
    if (!r.continue) break
  }
  if (!matched.length || matched.at(-1).continue) matched.push(defaultRoute)
  const channels = [...new Set(matched.flatMap((r) => r.channels))]
  return { routes: matched, channels }
}

/** Whether the silence is active now and whether it matches the labels */
export const silenceActive = (s, now = Date.now()) => s.startsAt <= now && s.endsAt > now
export const silenced = (silences, labels, now = Date.now()) => silences.find((s) => silenceActive(s, now) && matchLabels(s.matchers, labels)) ?? null

export { RESERVED }
