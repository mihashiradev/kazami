import { computed, reactive, ref, toRef, watch } from 'vue'
import { SUGGESTIONS, answerFor, mentionOptions } from '@/data/aiMock'
import { hostById } from '@/data/fleetMock'
import { useSettings } from '@/composables/useSettings'
import { useTelemetry } from '@/composables/useTelemetry'
import { MODELS, modelBy, modelView } from '@/data/llm'
import { t } from '@/i18n'

// The same Kazami AI as in hub/ai.js, on canned answers (data/aiMock). An answer goes through the same
// stages as a real one: thinking, the reasoning is typed out; answering, blocks appear
// one by one; done | stopped. Chats live while the tab is open.
export { SUGGESTIONS }

const settings = useSettings()
const HOUR = 3_600_000
const REASONING_STEP = 7 // reasoning characters per frame
const FRAME_MS = 1000 / 30
const BLOCK_MS = 260 // pause between answer blocks

const threads = reactive([])
let seq = 0
const uid = (p) => `${p}${Date.now().toString(36)}${(++seq).toString(36)}`
const find = (id) => threads.find((c) => c.id === id)
const running = (m) => m?.role === 'assistant' && ['thinking', 'answering'].includes(m.status)

/** Charts show the period that was selected when the question was asked */
function answerTo(question, tel) {
  const a = answerFor(question, tel)
  const dated = (c) => ({ ...c, labels: c.labels ?? tel.axisLabels.value, moments: c.labels ?? tel.labels.value })
  return { ...a, blocks: a.blocks.map((b) => (b.type === 'charts' ? { ...b, items: b.items.map(dated) } : b)) }
}

function finish(m, status) {
  clearInterval(m.timer)
  Object.assign(m, { status, finishedAt: Date.now() })
}

function play(m, full) {
  m.timer = setInterval(() => {
    m.reasoning = full.reasoning.slice(0, m.reasoning.length + REASONING_STEP)
    if (m.reasoning.length < full.reasoning.length) return
    clearInterval(m.timer)
    Object.assign(m, { status: 'answering', steps: full.steps })
    m.timer = setInterval(() => {
      m.blocks.push(full.blocks[m.blocks.length])
      if (m.blocks.length === full.blocks.length) finish(m, 'done')
    }, BLOCK_MS)
  }, FRAME_MS)
}

function put(chat, question, answer, at) {
  const user = { id: uid('m'), role: 'user', status: 'done', text: question, blocks: [], steps: [], reasoning: '', error: '' }
  const m = { id: uid('m'), role: 'assistant', status: 'thinking', text: '', reasoning: '', steps: [], blocks: [], error: '', startedAt: at, finishedAt: null }
  chat.messages.push(user, m)
  return chat.messages.at(-1)
}

// A couple of past chats, so that the switcher has some history
let seeded = false
function seed(tel) {
  if (seeded) return
  seeded = true
  if (!hostById('worker-01')) return
  for (const [i, q] of [SUGGESTIONS[2], SUGGESTIONS[0]].entries()) {
    const at = Date.now() - (i + 1) * 3 * HOUR
    const a = answerTo(q, tel)
    threads.push({ id: uid('c'), title: a.title, updatedAt: at, messages: [] })
    Object.assign(put(threads.at(-1), q, a, at), { status: 'done', reasoning: a.reasoning, steps: a.steps, blocks: a.blocks, finishedAt: at + 9000 })
  }
}

export function useAiChats() {
  seed(useTelemetry())
  return {
    chats: computed(() => [...threads].sort((a, b) => b.updatedAt - a.updatedAt)),
    status: computed(() => {
      const { ai } = settings.state
      const ok = ai.model && ai.providers[ai.model.provider]?.status === 'ok'
      return { enabled: ai.enabled, model: ok ? viewOf(ai.model) : null, left: ai.limits.perUserDaily, budget: true }
    }),
    load: async () => {},
    async rename(id, title) {
      find(id).title = title.trim()
    },
    async remove(id) {
      const i = threads.findIndex((c) => c.id === id)
      if (i >= 0) threads.splice(i, 1)
    },
  }
}

/** The open chat: id is a function, empty means a new chat */
export function useAiChat(id) {
  const tel = useTelemetry()
  seed(tel)
  const current = ref(id())
  watch(id, (v) => (current.value = v))
  const chat = computed(() => find(current.value))
  const stop = () => {
    const last = chat.value?.messages.at(-1)
    if (running(last)) finish(last, 'stopped')
  }
  return {
    messages: computed(() => chat.value?.messages ?? []),
    missing: computed(() => !!current.value && !chat.value),
    failed: ref(''),
    async ask(text) {
      const question = text.trim()
      const answer = answerTo(question, tel)
      stop()
      if (!chat.value) {
        const fresh = { id: uid('c'), title: answer.title, updatedAt: Date.now(), messages: [] }
        threads.push(fresh)
        current.value = fresh.id
      }
      chat.value.updatedAt = Date.now()
      play(put(chat.value, question, answer, Date.now()), answer)
      return chat.value.id
    },
    stop: async () => stop(),
  }
}

export const useMentions = () => ref(mentionOptions())

// ——— Settings ———
const local = (id, name, quality) => modelView({ provider: 'local', id, name, quality, speed: 'gpu', recommended: false, fast: false, inputUsd: 0, outputUsd: 0 })
export const LOCAL_MODELS = [local('qwen3:32b', 'qwen3:32b', 'mid'), local('llama3.1:8b', 'llama3.1:8b', 'low')]
const viewOf = (m) => modelBy(m.provider, m.id) ?? LOCAL_MODELS.find((x) => x.id === m.id) ?? local(m.id, m.id, 'mid')

const wait = (ms) => new Promise((done) => setTimeout(done, ms))
const refuse = (field, text) => Object.assign(new Error(text), { text, fields: { [field]: text } })

export function useAiSettings() {
  const { ai } = settings.state
  return {
    form: reactive({
      enabled: toRef(ai, 'enabled'),
      sendLogs: toRef(ai.data, 'sendLogs'),
      maskSecrets: toRef(ai.data, 'maskSecrets'),
      sendIps: toRef(ai.data, 'sendIps'),
      monthlyUsd: toRef(ai.limits, 'monthlyUsd'),
      perUserDaily: toRef(ai.limits, 'perUserDaily'),
    }),
    info: reactive({
      providers: computed(() =>
        Object.fromEntries(
          Object.entries(ai.providers)
            .filter(([, p]) => p.key)
            .map(([id, p]) => [id, { baseUrl: p.baseUrl ?? '', last4: p.key.last4, by: p.key.by, addedAt: p.key.addedAt, ok: p.status !== 'error', checkedAt: p.checkedAt, error: '' }]),
        ),
      ),
      model: toRef(ai, 'model'),
      fastModel: toRef(ai, 'fastModel'),
      usage: toRef(ai, 'usage'),
      models: computed(() => [...MODELS, ...(ai.providers.local.key ? LOCAL_MODELS : [])]),
    }),
    errors: ref({}),
    error: ref(''),
    canEdit: ref(true),
    load: async () => {},
    async connect(id, { baseUrl, key }) {
      await wait(1000)
      if (id === 'local' && !/^https?:\/\/\S+$/.test(baseUrl)) throw refuse('baseUrl', t('settings.ai.baseUrlError'))
      settings.setKey(id, key, baseUrl)
      const own = [...MODELS, ...LOCAL_MODELS].filter((m) => m.provider === id)
      if (!ai.model) settings.setModel('model', id, (own.find((m) => m.recommended) ?? own[0]).id)
      if (!ai.fastModel) settings.setModel('fastModel', id, (own.find((m) => m.fast) ?? own[0]).id)
    },
    async check(id) {
      await wait(800)
      Object.assign(ai.providers[id], { status: 'ok', checkedAt: Date.now() })
    },
    disconnect: async (id) => settings.removeKey(id),
    setModel: async (kind, provider, id) => settings.setModel(kind, provider, id),
  }
}
