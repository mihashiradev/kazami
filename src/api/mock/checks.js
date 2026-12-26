import { computed, reactive, ref } from 'vue'
import { useSettings } from '@/composables/useSettings'
import { useTelemetry } from '@/composables/useTelemetry'
import { useAlerting } from '@backend/alerting'
import { CHECKS, STATUS_PAGES, TODAY, phasesAt, tookAt, upAt } from '@/data/checksMock'
import { HOSTS, PROJECTS } from '@/data/mock'
import { projectById } from '@/data/fleetMock'
import { pagePoints } from '@/data/laneMock'
import { bodyOf, checkLanes, rowOf, uptimeOf, upParts } from '@/lib/checks'
import { sleep } from '@/lib/time'
import { t } from '@/i18n'

// The same checks and status pages as in hub/checks.js, on demo data. Edits live until the page is reloaded
const checks = reactive(CHECKS)
const pages = reactive(STATUS_PAGES)

const { state: settings } = useSettings()
export const checksOn = computed(() => settings.data.checks !== false)
export const checksUsed = computed(() => ({ working: checks.filter((c) => c.state !== 'paused').length, pages: pages.filter((p) => p.enabled).length }))

const NO_PROJECT = { id: null, name: t('sources.tokens.noProject'), letter: '–', tint: 'ink' }
const projectOf = (id) => projectById(id) ?? NO_PROJECT
const rows = computed(() => checks.map((c) => rowOf(c, projectOf, TODAY)))
const READY = { ready: computed(() => true), failed: computed(() => '') }
const refuse = (field, text) => Object.assign(new Error(text), { fields: { [field]: text } })

export function useChecks() {
  return { ...READY, rows, canChange: () => true, canAdd: computed(() => true) }
}
export function useCheckTargets() {
  return { projects: computed(() => PROJECTS), noProject: computed(() => true), hosts: computed(() => HOSTS.filter((h) => h.online).map((h) => ({ name: h.id, reason: '' }))) }
}

const FITS = { http: /^(https?:\/\/)?[\w.-]+(:\d+)?([/?].*)?$/i, tcp: /^\[?[\w.:-]+\]?:\d{1,5}$/, ping: /^[\w.:-]+$/, dns: /^[\w.-]+$/ }
const fits = (body) => {
  if (!FITS[body.kind].test(body.target)) throw refuse('target', t(`checks.demo.bad.${body.kind}`))
}
/** Reply to a test request: a known address replies the same way as in the list */
export async function tryCheck(form) {
  const body = bodyOf(form)
  fits(body)
  await sleep(900)
  const known = checks.find((c) => c.kind === body.kind && c.target.replace(/^https:\/\//, '') === body.target.replace(/^https:\/\//, ''))
  const secure = form.kind === 'http' ? !body.target.startsWith('http:') : form.kind === 'tcp' && form.tls
  if (known?.state === 'down') return { ok: false, code: known.code, detail: known.detail, status: known.status, ms: known.ms, cert: known.cert }
  return { ok: true, code: '', detail: '', status: 200, ms: known?.ms ?? 96, cert: known?.cert ?? (secure ? { from: new Date(Date.now() - 20 * 86_400_000).toISOString(), to: new Date(Date.now() + 70.5 * 86_400_000).toISOString() } : null) }
}

let seq = 0
export async function saveCheck(old, form) {
  const body = bodyOf(form)
  fits(body)
  if (checks.some((c) => c.name === body.name && c.id !== old?.id)) throw refuse('name', t('checks.demo.bad.name'))
  if (body.kind === 'http' && !/^https?:/.test(body.target)) body.target = `https://${body.target}`
  if (old) {
    Object.assign(checks.find((c) => c.id === old.id), body)
    return old.id
  }
  const now = new Date().toISOString()
  const fresh = { ...body, id: `new-${++seq}`, state: 'new', problem: '', since: null, lastAt: null, ms: 96, code: '', detail: '', status: 0, cert: null, days: [], incidents: [], createdAt: now, version: 1 }
  checks.push(fresh)
  // The first reply arrives after a couple of seconds
  sleep(2500).then(() => {
    const c = checks.find((x) => x.id === fresh.id)
    if (c?.state === 'new') Object.assign(c, { state: 'up', since: new Date().toISOString(), lastAt: new Date().toISOString(), days: [{ day: TODAY, good: 1, total: 1, ms: 96 }] })
  })
  return fresh.id
}
export async function pauseCheck({ id }, paused) {
  const c = checks.find((x) => x.id === id)
  if (paused) c.pausedAt = Date.now()
  c.state = paused ? 'paused' : 'up'
}
export async function removeCheck(id) {
  checks.splice(checks.findIndex((c) => c.id === id), 1)
  for (const p of pages) p.checks = p.checks.filter((c) => c.id !== id)
}

export function useCheckPage(id) {
  const tel = useTelemetry()
  const alerting = useAlerting()
  const raw = computed(() => checks.find((c) => c.id === id()))
  const check = computed(() => raw.value && rowOf(raw.value, projectOf, TODAY))
  const points = pagePoints(tel)
  const data = computed(() => {
    const c = raw.value
    const times = points.tips.value.map((_, i) => points.timeAt(i))
    if (!c) return { up: [], took: [], phases: {} }
    const took = tookAt(c, times)
    return { up: times.map((at) => upAt(c, at)), took, before: tookAt({ ...c, state: 'up', incidents: [] }, times.map((at) => at - 86_400_000), 'y'), phases: phasesAt(c, took) }
  })
  return {
    ...READY, state: computed(() => (raw.value ? 'ready' : 'missing')), check, reload: () => {}, canChange: computed(() => true),
    points, drawn: computed(() => true),
    lanes: computed(() => checkLanes(data.value)),
    parts: computed(() => upParts(data.value.up)),
    closer: computed(() => null),
    alerts: computed(() => alerting.active.value.filter((a) => a.status === 'firing' && raw.value && a.labels.check === raw.value.name).map((a) => ({ id: a.key, name: a.rule.name, severity: a.rule.severity }))),
    ruleOn: computed(() => alerting.state.rules.some((r) => r.id === 'r-check' && r.enabled)),
    pages: computed(() => pages.filter((p) => p.checks.some((c) => c.id === id()))),
  }
}

export function useStatusPages() {
  return {
    ...READY, pages: computed(() => pages), checks: rows, canRead: computed(() => true), canChange: computed(() => true),
    async save(old, form) {
      if (pages.some((p) => p.slug === form.slug && p.id !== old?.id)) throw refuse('slug', t('checks.demo.bad.slug'))
      const body = JSON.parse(JSON.stringify(form))
      if (old) Object.assign(pages.find((p) => p.id === old.id), body)
      else pages.push({ ...body, id: `page-${++seq}`, version: 1, createdAt: new Date().toISOString() })
    },
    async remove(id) {
      pages.splice(pages.findIndex((p) => p.id === id), 1)
    },
  }
}

export function usePublicStatus(slug) {
  const mine = computed(() => pages.find((p) => p.slug === slug() && p.enabled))
  const month = Date.now() - 30 * 86_400_000
  const page = computed(() => {
    if (!mine.value || !checksOn.value) return null
    const shown = mine.value.checks.map((x) => ({ name: x.name, c: checks.find((c) => c.id === x.id) })).filter((x) => x.c)
    return {
      title: mine.value.title, text: mine.value.text, today: TODAY, updatedAt: new Date().toISOString(),
      checks: shown.map(({ name, c }) => ({ name, state: ['up', 'down'].includes(c.state) ? c.state : 'unknown', uptime: uptimeOf(c.days, 90, TODAY), days: c.days.map((d) => ({ day: d.day, uptime: (d.good / d.total) * 100 })) })),
      incidents: shown.flatMap(({ name, c }) => c.incidents.filter((i) => !i.endedAt || Date.parse(i.endedAt) > month).map(({ startedAt, endedAt }) => ({ name, startedAt, endedAt }))).sort((a, b) => b.startedAt.localeCompare(a.startedAt)),
    }
  })
  return { page, missing: computed(() => !mine.value), off: computed(() => !!mine.value && !checksOn.value), failed: ref(false) }
}
