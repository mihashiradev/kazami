import { reactive } from 'vue'
import { SUGGESTIONS, answerFor } from '@/data/aiMock'
import { useTelemetry } from '@/composables/useTelemetry'
import { t } from '@/i18n'

// Kazami AI chats: the list, messages and "streaming" answer generation.
// For now the answer is prepared locally (data/aiMock), but a message goes through the same
// stages as a real stream from a model:
//   thinking  — the reasoning is being typed;
//   answering — answer blocks appear one by one;
//   done | stopped.
// Chats live while the tab is open; storing them on the hub comes later.

const state = reactive({ chats: [] })
const timers = new Map()
let seq = 0
const uid = (p) => `${p}${Date.now().toString(36)}${(++seq).toString(36)}`

const REASONING_CPS = 220 // reasoning characters per second
const BLOCK_MS = 260 // pause between answer blocks

function find(id) {
  return state.chats.find((c) => c.id === id) ?? null
}

function createChat() {
  const chat = { id: uid('c'), title: t('ai.newChat'), createdAt: Date.now(), messages: [] }
  state.chats.unshift(chat)
  return chat
}

function clear(msgId) {
  clearInterval(timers.get(msgId))
  timers.delete(msgId)
}

function stop(msg) {
  if (!msg || msg.status === 'done' || msg.status === 'stopped') return
  clear(msg.id)
  msg.reasoningShown = msg.reasoning
  msg.status = 'stopped'
}

function run(msg) {
  const step = Math.max(2, Math.round(REASONING_CPS / 30))
  const id = setInterval(() => {
    if (msg.status === 'thinking') {
      msg.reasoningShown = msg.reasoning.slice(0, msg.reasoningShown.length + step)
      if (msg.reasoningShown.length >= msg.reasoning.length) {
        clear(msg.id)
        msg.status = 'answering'
        timers.set(
          msg.id,
          setInterval(() => {
            msg.visible++
            if (msg.visible >= msg.blocks.length) {
              clear(msg.id)
              msg.status = 'done'
            }
          }, BLOCK_MS),
        )
      }
    }
  }, 1000 / 30)
  timers.set(msg.id, id)
}

// A couple of past chats, so that the switcher has some history
const SEED = [SUGGESTIONS[2], SUGGESTIONS[0]]
let seeded = false

export function useAiChat() {
  const tel = useTelemetry()

  if (!seeded) {
    seeded = true
    SEED.forEach((q, i) => {
      const chat = createChat()
      chat.createdAt = Date.now() - (i + 1) * 3 * 3600000
      const msg = send(chat, q)
      clear(msg.id)
      Object.assign(msg, { status: 'done', reasoningShown: msg.reasoning, visible: msg.blocks.length })
    })
  }

  function send(chat, text, { period } = {}) {
    const question = text.trim()
    if (!question) return null
    // The previous answer is still being written: stop it, as chat interfaces do
    stop(chat.messages.findLast((m) => m.role === 'assistant'))

    chat.messages.push({ id: uid('m'), role: 'user', text: question })
    const answer = answerFor(question, tel)
    if (chat.messages.length === 1) chat.title = answer.title

    const msg = reactive({
      id: uid('m'),
      role: 'assistant',
      status: 'thinking',
      period: period ?? tel.state.period,
      startedAt: Date.now(),
      reasoning: answer.reasoning,
      reasoningShown: '',
      steps: answer.steps,
      blocks: answer.blocks,
      visible: 0,
    })
    chat.messages.push(msg)
    run(msg)
    return msg
  }

  return {
    chats: state.chats,
    find,
    createChat,
    send,
    stop,
    removeChat(id) {
      const i = state.chats.findIndex((c) => c.id === id)
      if (i >= 0) state.chats.splice(i, 1)
    },
  }
}
