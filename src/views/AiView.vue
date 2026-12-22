<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ChevronsUpDown, Plus } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import AiComposer from '@/components/ai/AiComposer.vue'
import AiChatList from '@/components/ai/AiChatList.vue'
import AiReasoning from '@/components/ai/AiReasoning.vue'
import AiAnswer from '@/components/ai/AiAnswer.vue'
import { SUGGESTIONS, useAiChat, useAiChats } from '@backend/ai'
import { useAction } from '@/composables/useAction'
import { useAuth } from '@/composables/useAuth'
import { DEMO } from '@/data/instance'
import { QUALITY } from '@/data/llm'
import { t } from '@/i18n'

// Kazami AI: questions about the fleet in plain language. An empty chat shows a greeting,
// suggestions and the input field in the center; with the first question the field moves down,
// and the answer is built step by step: reasoning → charts → metrics → conclusions.
const route = useRoute()
const router = useRouter()
const auth = useAuth()
const { chats, status, load, rename, remove } = useAiChats()
const { messages, missing, failed, ask: send, stop } = useAiChat(() => String(route.params.id ?? ''))
const { busy: sending, error, clear, run } = useAction()
const loadFailed = ref('')
load().catch((e) => (loadFailed.value = e.text ?? String(e)))

const chat = computed(() => chats.value.find((c) => c.id === route.params.id))
const last = computed(() => messages.value.at(-1))
const busy = computed(() => last.value?.role === 'assistant' && ['thinking', 'answering'].includes(last.value.status))

// The chat was deleted, here or in another tab
watch(missing, (gone) => gone && router.replace('/ai'), { immediate: true })

// A ready question arrives in the URL, for example from an alert card. The person sends it themselves
const draft = ref(String(route.query.ask ?? ''))
if (route.query.ask) router.replace({ path: route.path })
const period = ref(null)
const composer = ref(null)
const page = ref(null)

// ——— Scrolling: stick to the bottom until the user scrolls up ———
const scroller = () => page.value?.closest('.shell__main')
let stick = true
let alive = true
function onScroll() {
  const el = scroller()
  if (el) stick = el.scrollHeight - el.scrollTop - el.clientHeight < 120
}
let scrollEl = null
onMounted(() => {
  scrollEl = scroller()
  scrollEl?.addEventListener('scroll', onScroll, { passive: true })
  nextTick(() => toBottom(false))
})
onBeforeUnmount(() => {
  alive = false
  scrollEl?.removeEventListener('scroll', onScroll)
})

function toBottom(smooth = true) {
  const el = scroller()
  if (el) el.scrollTo({ top: el.scrollHeight, behavior: smooth ? 'smooth' : 'auto' })
}
watch([last, () => messages.value.length], () => stick && nextTick(() => toBottom(false)), { deep: true })
watch(
  () => route.params.id,
  () => {
    stick = true
    clear()
    nextTick(() => toBottom(false))
  },
)

async function ask(question) {
  if (sending.value || blocked.value) return
  const from = route.params.id
  const id = await run(() => send(question, period.value))
  if (!id || !alive) return // refused: the question stays in the field
  if (draft.value.trim() === question.trim()) draft.value = ''
  if (route.params.id !== from) return // another chat was opened while we were sending
  if (!from) router.replace(`/ai/${id}`)
  stick = true
  nextTick(() => {
    toBottom()
    composer.value?.focus()
  })
}
/** Retry a question that could not be answered */
const retry = (m) => ask(messages.value[messages.value.indexOf(m) - 1].text)

function newChat() {
  draft.value = ''
  router.push('/ai')
  nextTick(() => composer.value?.focus())
}

const title = computed(() => chat.value?.title || t('ai.newChat'))

// ——— Whether one can ask and who will answer ———
const FEW = 10
const blocked = computed(() => {
  const s = status.value
  if (!s) return ''
  if (!s.enabled) return t('ai.view.off')
  if (!s.model) return t('ai.view.noModel')
  if (!s.budget) return t('ai.view.noBudget')
  return s.left ? '' : t('ai.view.noQuestions')
})
const few = computed(() => (!blocked.value && status.value?.left <= FEW ? t('ai.view.left', status.value.left) : ''))
const model = computed(() => status.value?.model)
const weak = computed(() => model.value && model.value.quality !== 'high' && t('ai.view.weakModel', { quality: QUALITY[model.value.quality].label.toLowerCase() }))
const mayTune = computed(() => auth.allowed('org'))
</script>

<template>
  <PageTopBar title="Kazami AI">
    <template #title>
      <UiPopover :width="320">
        <template #trigger="{ toggle, open }">
          <button type="button" class="ai-switch" :aria-expanded="open" aria-haspopup="dialog" @click="toggle">
            <span>{{ title }}</span>
            <ChevronsUpDown :size="13" aria-hidden="true" />
          </button>
        </template>
        <template #default="{ close }">
          <AiChatList :chats="chats" :current="chat?.id" :rename="rename" :remove="remove" @open="close" />
        </template>
      </UiPopover>
    </template>

    <UiButton size="sm" class="ai-new" @click="newChat">
      <Plus />
      <span class="hide-sm">{{ t('ai.newChat') }}</span>
    </UiButton>
  </PageTopBar>

  <div ref="page" class="ai-page" :class="{ 'is-empty': !messages.length }">
    <p v-if="failed || loadFailed" class="ai-page__failed" role="alert">{{ failed || loadFailed }}</p>

    <!-- Empty chat -->
    <section v-else-if="!route.params.id && !messages.length" class="ai-hello">
      <h1>{{ t('ai.view.hello') }}</h1>
      <ul class="ai-hello__suggest">
        <li v-for="s in SUGGESTIONS" :key="s">
          <button type="button" :disabled="!!blocked || sending" @click="ask(s)">{{ s }}</button>
        </li>
      </ul>
      <AiComposer
        ref="composer"
        v-model="draft"
        v-model:period="period"
        :placeholder="t('ai.view.placeholder')"
        :disabled="!!blocked || sending"
        autofocus
        @submit="ask"
      />
      <p v-if="error" class="ai-hello__note is-bad" role="alert">{{ error }}</p>
      <p v-else-if="blocked" class="ai-hello__note">
        {{ blocked }}
        <RouterLink v-if="mayTune" to="/settings/ai">{{ status.enabled && !status.model ? t('ai.view.connect') : t('ai.view.aiSettings') }}</RouterLink>
      </p>
      <p v-else-if="model" class="ai-hello__note">
        {{ t('ai.view.answeredBy') }} <RouterLink v-if="mayTune" to="/settings/ai">{{ model.name }}</RouterLink><template v-else>{{ model.name }}</template>
        <template v-if="weak"> · {{ weak }}</template>
        <template v-if="few"> · {{ few }}</template>
        <template v-if="DEMO"> · {{ t('ai.view.demoNote') }}</template>
      </p>
    </section>

    <!-- Conversation -->
    <template v-else-if="messages.length">
      <div class="ai-thread" aria-live="polite">
        <template v-for="m in messages" :key="m.id">
          <div v-if="m.role === 'user'" class="ai-msg is-user">
            <p>{{ m.text }}</p>
          </div>
          <div v-else class="ai-msg is-assistant">
            <AiReasoning :msg="m" />
            <AiAnswer v-if="m.status !== 'thinking'" :msg="m" @ask="ask" @retry="retry(m)" />
          </div>
        </template>
      </div>

      <div class="ai-dock">
        <p v-if="error || blocked || few" class="ai-dock__note" :class="{ 'is-bad': error }" :role="error ? 'alert' : undefined">{{ error || blocked || few }}</p>
        <AiComposer
          ref="composer"
          v-model="draft"
          v-model:period="period"
          :busy="busy"
          :disabled="!!blocked || sending"
          :placeholder="t('ai.view.followUp')"
          @submit="ask"
          @stop="run(stop)"
        />
      </div>
    </template>
  </div>
</template>

<style scoped>
/* ——— Title with the chat switcher ——— */
.ai-switch {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: min(46vw, 420px);
  height: 30px;
  padding: 0 8px;
  border-radius: 8px;
  font-size: 14px;
  font-weight: 500;
  transition: background 0.15s;
}

.ai-switch span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ai-switch svg {
  flex: none;
  color: var(--color-ash-gray);
}

.ai-switch:hover {
  background: var(--hover-bg);
}

.ai-new {
  color: var(--color-slate-gray);
}

/* ——— Page ——— */
.ai-page {
  --ai-w: 760px;
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-height: calc(100% - 56px);
  padding: 0 24px;
}

.ai-page.is-empty {
  justify-content: center;
  padding-bottom: 12vh;
}

.ai-hello {
  display: flex;
  flex-direction: column;
  gap: 26px;
  width: 100%;
  max-width: var(--ai-w);
  margin: 0 auto;
}

.ai-hello h1 {
  font-family: var(--font-display);
  font-size: 34px;
  font-weight: 400;
  letter-spacing: -0.6px;
  text-align: center;
}

.ai-hello__suggest {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
  margin: 8px 0 0;
  padding: 0;
  list-style: none;
}

.ai-hello__suggest button {
  width: 100%;
  height: 100%;
  min-height: 52px;
  padding: 10px 14px;
  border: 1px solid var(--border-hairline);
  border-radius: 14px;
  font-size: 13px;
  line-height: 1.4;
  text-align: left;
  color: var(--color-ink-soft);
  transition: background 0.15s, border-color 0.15s, transform 0.2s var(--ease-out);
}

.ai-hello__suggest button:hover {
  border-color: transparent;
  background: var(--surface-card-mist);
}

.ai-hello__suggest button:disabled {
  opacity: 0.5;
  pointer-events: none;
}

.ai-hello__note {
  margin-top: -14px;
  font-size: 11.5px;
  text-align: center;
  color: var(--color-ash-gray);
}

.ai-hello__note a {
  color: var(--color-slate-gray);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.ai-hello__note.is-bad,
.ai-dock__note.is-bad {
  color: var(--status-crit);
}

.ai-dock__note {
  padding: 0 4px 8px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.ai-page__failed {
  margin: auto;
  font-size: 13.5px;
  color: var(--color-slate-gray);
}

/* ——— Conversation ——— */
.ai-thread {
  display: flex;
  flex-direction: column;
  gap: 28px;
  width: 100%;
  max-width: var(--ai-w);
  margin: 0 auto;
  padding: 28px 0 36px;
}

.ai-msg.is-user {
  align-self: flex-end;
  max-width: 78%;
}

.ai-msg.is-user p {
  padding: 9px 14px;
  border-radius: 16px;
  font-size: 14px;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  background: var(--surface-card-mist);
}

.ai-msg.is-assistant {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.ai-msg__stopped {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.ai-dock {
  position: sticky;
  bottom: 0;
  z-index: 10;
  width: 100%;
  max-width: calc(var(--ai-w) + 24px);
  margin: auto auto 0;
  padding: 12px 12px 18px;
  background: linear-gradient(to bottom, color-mix(in srgb, var(--color-paper-white) 0%, transparent), var(--color-paper-white) 28%);
}

@container (max-width: 640px) {
  .ai-hello__suggest {
    grid-template-columns: minmax(0, 1fr);
  }

  .ai-hello h1 {
    font-size: 28px;
  }

  .ai-msg.is-user {
    max-width: 92%;
  }
}

@media (max-width: 639.98px) {
  .ai-page {
    padding: 0 14px;
  }

  .ai-dock {
    padding: 10px 0 12px;
  }
}
</style>
