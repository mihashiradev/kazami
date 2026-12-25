// @ts-check
import { computed, onScopeDispose, reactive, ref, shallowRef, watch } from 'vue'
import { api, apiStream } from '../client'
import { savedAt, useAutosave } from './autosave'
import { useAuth } from './auth'
import { containerList, hostList } from './fleet'
import { modelView } from '@/data/llm'
import { peakOf } from '@/lib/chart'
import { unitFormat } from '@/lib/promql/format'
import { axisLabels, sleep, stamp } from '@/lib/time'
import { t } from '@/i18n'

// Kazami AI: chats and settings. The hub answers: the answer is written there even if the page was closed,
// and the page only watches it appear.
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const ms = (iso) => (iso ? Date.parse(iso) : null)

// ——— The answer in the shape that AiAnswer draws ———
/** @param {any} l */
const linkOf = (l) => (l ? { path: l.path, query: l.query ?? {} } : null)

/** @param {any} c */
export function chartOf(c) {
  const from = Date.parse(c.from)
  const times = c.series[0].values.map((_, i) => from + i * c.stepMs)
  const top = peakOf(c.series.map((s) => s.values), Math.abs)
  const f = unitFormat(c.unit, Math.max(top, Math.abs(c.threshold ?? 0)))
  return {
    title: c.title,
    subtitle: `${stamp(times[0])} – ${stamp(times.at(-1))}`,
    unit: f.suffix,
    decimals: f.decimals,
    labels: axisLabels(times),
    moments: times.map((x) => stamp(x)),
    series: c.series.map((s) => ({ name: s.name, values: s.values.map((v) => (v == null ? null : v / f.scale)) })),
    threshold: c.threshold == null ? null : { value: c.threshold / f.scale, label: c.thresholdLabel },
    max: c.unit === 'percent' && top <= 100 ? 100 : null,
    to: { path: '/metrics', query: { q: c.query, from: String(Math.floor(from / 1000)), to: String(Math.ceil(times.at(-1) / 1000)) } },
    query: c.query,
    legend: c.legend,
    widgetUnit: c.unit,
  }
}

/** @param {any} b */
function blockOf(b) {
  switch (b.type) {
    case 'charts': return { type: b.type, items: b.charts.map(chartOf) }
    case 'metrics': return { type: b.type, title: b.title, rows: b.metrics.map((r) => ({ label: r.label, value: r.value, delta: r.change, tone: r.tone, to: linkOf(r.link) })) }
    case 'verdict': return { type: b.type, title: b.title, rows: b.areas }
    case 'bullets': return { type: b.type, ordered: !!b.ordered, items: b.points }
    case 'next': return { type: b.type, items: b.next.map((n) => ({ label: n.label, prompt: n.question, to: linkOf(n.link) })) }
  }
  return { type: b.type, text: b.text ?? '' }
}

/** @param {any} s */
const stepOf = (s) => ({
  kind: s.kind,
  text: [t(`ai.step.${s.kind}`), s.text].filter(Boolean).join(': '),
  to: linkOf(s.link),
})

/** @param {any} m */
const messageOf = (m) => ({
  id: m.id,
  role: m.role,
  status: m.status,
  text: m.text,
  reasoning: m.reasoning,
  steps: m.steps.map(stepOf),
  blocks: m.blocks.map(blockOf),
  model: m.model,
  startedAt: ms(m.createdAt),
  finishedAt: ms(m.finishedAt),
  error: m.error ?? '',
})
const running = (m) => m?.role === 'assistant' && ['thinking', 'answering'].includes(m.status)

// ——— Chats ———
const chats = ref(/** @type {{ id: string, title: string, updatedAt: number }[]} */ ([]))
const chatOf = (c) => ({ id: c.id, title: c.title, updatedAt: Date.parse(c.updatedAt) })
const loadChats = async () => void (chats.value = (await api('get', '/orgs/{org}/ai/chats', { params: { org: org() } })).items.map(chatOf))

const status = shallowRef(/** @type {any} */ (null))
async function loadStatus() {
  const s = await api('get', '/orgs/{org}/ai', { params: { org: org() } })
  status.value = { ...s, model: s.model && modelView(s.model) }
}
watch(() => auth.org.value?.id, () => ((chats.value = []), (status.value = null)))

/** The list of chats and what to know before asking: the model and how many questions are left */
export function useAiChats() {
  return {
    chats,
    status,
    load: () => Promise.all([loadChats(), loadStatus()]),
    async rename(id, title) {
      await api('patch', '/orgs/{org}/ai/chats/{id}', { params: { org: org(), id }, body: { title } })
      await loadChats()
    },
    async remove(id) {
      await api('delete', '/orgs/{org}/ai/chats/{id}', { params: { org: org(), id } })
      chats.value = chats.value.filter((c) => c.id !== id)
    },
  }
}

const RETRY_MS = 1000

/** The open chat: id is a function, empty means a new chat */
export function useAiChat(id) {
  const messages = ref(/** @type {ReturnType<typeof messageOf>[]} */ ([]))
  const missing = ref(false)
  const failed = ref('')
  let shown = ''
  /** @type {AbortController | null} */
  let watching = null

  function apply(m, u, chat) {
    if (u.first) Object.assign(m, { reasoning: '', steps: [], blocks: [] })
    Object.assign(m, { status: u.status, model: u.model, error: u.error ?? '' })
    m.reasoning += u.reasoning ?? ''
    if (u.steps) m.steps.push(...u.steps.map(stepOf))
    for (const { index, block } of u.blocks ?? []) m.blocks[index] = blockOf(block)
    m.blocks.length = u.total
    if (!running(m)) m.finishedAt ??= Date.now()
    const one = u.title && chats.value.find((c) => c.id === chat)
    if (one) one.title = u.title
  }

  /** Follows the answer to the end; reconnects if the connection drops */
  async function follow(chat, message) {
    watching?.abort()
    const mine = (watching = new AbortController())
    const m = messages.value.find((x) => x.id === message)
    if (!m) return
    while (running(m) && !mine.signal.aborted) {
      try {
        await apiStream('get', '/orgs/{org}/ai/chats/{id}/messages/{message}/events', { params: { org: org(), id: chat, message }, signal: mine.signal }, (u) =>
          !mine.signal.aborted && apply(m, u, chat))
      } catch (e) {
        if (mine.signal.aborted) return
        if (e.status) return void Object.assign(m, { status: 'error', error: e.text })
      }
      if (running(m)) await sleep(RETRY_MS)
    }
  }

  async function open(chat) {
    watching?.abort()
    shown = chat
    messages.value = []
    missing.value = false
    failed.value = ''
    if (!chat) return
    try {
      const thread = await api('get', '/orgs/{org}/ai/chats/{id}', { params: { org: org(), id: chat } })
      if (shown !== chat) return
      messages.value = thread.messages.map(messageOf)
      const last = messages.value.at(-1)
      if (running(last)) follow(chat, last?.id)
    } catch (e) {
      if (shown !== chat) return
      if (e.status === 404) missing.value = true
      else failed.value = e.text ?? String(e)
    }
  }
  watch(id, (v) => (v ?? '') !== shown && open(v ?? ''), { immediate: true })
  onScopeDispose(() => watching?.abort())

  return {
    messages,
    missing,
    failed,
    /** Asks a question; returns the chat id. The hub stops the previous answer at that */
    async ask(text, period) {
      const mine = shown
      try {
        const a = await api('post', '/orgs/{org}/ai/messages', { params: { org: org() }, body: { chat: mine, text, period: period ?? '' } })
        if (shown !== mine) return a.chat.id
        const old = messages.value.at(-1)
        if (old && running(old)) old.status = 'stopped'
        messages.value.push(messageOf(a.question), messageOf(a.answer))
        shown = a.chat.id
        chats.value = [chatOf(a.chat), ...chats.value.filter((c) => c.id !== a.chat.id)]
        follow(a.chat.id, a.answer.id)
        return a.chat.id
      } finally {
        loadStatus().catch(() => {})
      }
    },
    stop: () => api('post', '/orgs/{org}/ai/chats/{id}/stop', { params: { org: org(), id: shown } }),
  }
}

export const SUGGESTIONS = [t('ai.suggest.attention'), t('ai.suggest.containers'), t('ai.suggest.disks')]

/** Who can be mentioned with @ */
export function useMentions() {
  hostList.use()
  containerList.use()
  return computed(() => [
    ...hostList.items.value.map((h) => ({ value: h.name, kind: t('ai.mention.host') })),
    ...[...new Set(containerList.items.value.map((c) => c.name))].map((name) => ({ value: name, kind: t('ai.mention.container') })),
  ])
}

// ——— Settings ———
export function useAiSettings() {
  const form = reactive({ enabled: false, sendLogs: true, maskSecrets: true, sendIps: false, monthlyUsd: 50, perUserDaily: 50 })
  const info = reactive({
    providers: /** @type {Record<string, any>} */ ({}),
    model: /** @type {any} */ (null),
    fastModel: /** @type {any} */ (null),
    usage: { monthUsd: 0, requests: 0, topUser: '' },
    models: /** @type {any[]} */ ([]),
  })
  let version = 0
  /** @param {any} [provider] */
  const path = (provider) => ({ params: { org: org(), provider } })

  function show(s) {
    version = s.version
    Object.assign(info, { model: s.model, fastModel: s.fastModel, usage: s.usage })
    info.providers = Object.fromEntries(
      s.providers.map((p) => [p.id, { baseUrl: p.baseUrl, last4: p.key.setAt ? p.key.last4 : null, by: p.addedBy, addedAt: ms(p.addedAt), ok: p.ok, checkedAt: ms(p.checkedAt), error: p.error ?? '' }]),
    )
    saver.reset({ enabled: s.enabled, ...s.data, ...s.limits })
  }
  const loadModels = async () => void (info.models = (await api('get', '/orgs/{org}/settings/ai/models', path())).items.map(modelView))
  async function load() {
    show(await api('get', '/orgs/{org}/settings/ai', path()))
    await loadModels()
  }
  const send = (body) =>
    api('patch', '/orgs/{org}/settings/ai', { ...path(), body, version }).catch(async (e) => {
      if (e.code === 'version_mismatch') await load() // someone else changed the settings — show their version
      throw e
    })
  const saver = useAutosave(
    form,
    async (body) => {
      const fresh = await send(body)
      version = fresh.version
      if ('enabled' in body) await auth.reload() // the section appears in the menu or leaves it
    },
    { valid: (k, v) => (k === 'monthlyUsd' ? Number.isInteger(v) && v >= 0 : k === 'perUserDaily' ? Number.isInteger(v) && v >= 1 : true), undo: ['enabled'] },
  )

  return {
    form,
    info,
    errors: saver.errors,
    error: saver.error,
    canEdit: computed(() => auth.allowed('org', 'write')),
    load,
    /** The key goes to the hub and does not come back. Without a key the old one stays */
    async connect(provider, { baseUrl, key }) {
      show(await api('put', '/orgs/{org}/settings/ai/providers/{provider}', { ...path(provider), body: { baseUrl, ...(key && { key }) } }))
      savedAt.value = Date.now()
      await loadModels()
    },
    async check(provider) {
      show(await api('post', '/orgs/{org}/settings/ai/providers/{provider}/check', path(provider)))
      await loadModels()
    },
    async disconnect(provider) {
      show(await api('delete', '/orgs/{org}/settings/ai/providers/{provider}', path(provider)))
      savedAt.value = Date.now()
      await loadModels()
    },
    /** @param {'model' | 'fastModel'} kind */
    async setModel(kind, provider, model) {
      show(await send({ [kind]: { provider, id: model } }))
      savedAt.value = Date.now()
    },
  }
}
