<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Check, ChevronsUpDown, Plus } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import AiComposer from '@/components/ai/AiComposer.vue'
import AiReasoning from '@/components/ai/AiReasoning.vue'
import AiAnswer from '@/components/ai/AiAnswer.vue'
import { useAiChat } from '@/composables/useAiChat'
import { SUGGESTIONS } from '@/data/aiMock'
import { timeAgo } from '@/lib/format'
import { useSettings } from '@/composables/useSettings'
import { QUALITY, modelBy } from '@/data/llm'
import { t } from '@/i18n'

// Kazami AI: questions about the fleet in plain language. An empty chat shows a greeting,
// suggestions and the input field in the center; with the first question the field moves down,
// and the answer is built step by step: reasoning → charts → metrics → conclusions.
const route = useRoute()
const router = useRouter()
const ai = useAiChat()

const chat = computed(() => (route.params.id ? ai.find(route.params.id) : null))
const messages = computed(() => chat.value?.messages ?? [])
const last = computed(() => messages.value.at(-1))
const busy = computed(() => last.value?.role === 'assistant' && ['thinking', 'answering'].includes(last.value.status))

// A link to a chat that no longer exists (after a reload, for example) goes to a new chat
watch(
  () => route.params.id,
  (id) => id && !ai.find(id) && router.replace('/ai'),
  { immediate: true },
)

const draft = ref('')
const period = ref(null)
const composer = ref(null)
const page = ref(null)

// ——— Scrolling: stick to the bottom until the user scrolls up ———
const scroller = () => page.value?.closest('.shell__main')
let stick = true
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
onBeforeUnmount(() => scrollEl?.removeEventListener('scroll', onScroll))

function toBottom(smooth = true) {
  const el = scroller()
  if (el) el.scrollTo({ top: el.scrollHeight, behavior: smooth ? 'smooth' : 'auto' })
}
watch(
  () => [last.value?.reasoningShown?.length, last.value?.visible, messages.value.length],
  () => stick && nextTick(() => toBottom(false)),
)
watch(
  () => route.params.id,
  () => {
    stick = true
    nextTick(() => toBottom(false))
  },
)

function ask(question) {
  let c = chat.value
  if (!c) {
    c = ai.createChat()
    router.replace(`/ai/${c.id}`)
  }
  ai.send(c, question, { period: period.value })
  draft.value = ''
  stick = true
  nextTick(() => {
    toBottom()
    composer.value?.focus()
  })
}

function stop() {
  ai.stop(last.value)
}

function newChat() {
  if (busy.value) stop()
  draft.value = ''
  router.push('/ai')
  nextTick(() => composer.value?.focus())
}

const title = computed(() => chat.value?.title ?? t('ai.newChat'))
const history = computed(() => [...ai.chats].sort((a, b) => b.createdAt - a.createdAt))
const ago = (ms) => timeAgo(Math.round((Date.now() - ms) / 60000))

// Which model answers comes from the organization settings; a weak model is a reason to double-check answers
const settings = useSettings()
const aiModel = computed(() => {
  const ai = settings.state.ai
  if (!ai.enabled) return { off: true }
  const m = ai.model && modelBy(ai.model.provider, ai.model.id)
  if (!m || ai.providers[m.provider]?.status !== 'ok') return { missing: true }
  return { name: m.name, quality: QUALITY[m.quality], weak: m.quality !== 'high' }
})
</script>

<template>
  <PageTopBar title="Kazami AI">
    <template #title>
      <UiPopover :width="300">
        <template #trigger="{ toggle, open }">
          <button type="button" class="ai-switch" :aria-expanded="open" aria-haspopup="dialog" @click="toggle">
            <span>{{ title }}</span>
            <ChevronsUpDown :size="13" aria-hidden="true" />
          </button>
        </template>
        <template #default="{ close }">
          <p class="ai-switch__label">{{ t('ai.view.chats') }}</p>
          <ul class="ai-switch__list">
            <li v-for="c in history" :key="c.id">
              <RouterLink :to="`/ai/${c.id}`" class="ai-switch__item" :class="{ 'is-current': c.id === chat?.id }" @click="close">
                <span class="ai-switch__title">{{ c.title }}</span>
                <small>{{ ago(c.createdAt) }}</small>
                <Check v-if="c.id === chat?.id" :size="14" aria-hidden="true" />
              </RouterLink>
            </li>
          </ul>
        </template>
      </UiPopover>
    </template>

    <UiButton size="sm" class="ai-new" @click="newChat">
      <Plus />
      <span class="hide-sm">{{ t('ai.newChat') }}</span>
    </UiButton>
  </PageTopBar>

  <div ref="page" class="ai-page" :class="{ 'is-empty': !messages.length }">
    <!-- Empty chat -->
    <section v-if="!messages.length" class="ai-hello">
      <h1>{{ t('ai.view.hello') }}</h1>
      <ul class="ai-hello__suggest">
        <li v-for="s in SUGGESTIONS" :key="s">
          <button type="button" @click="ask(s)">{{ s }}</button>
        </li>
      </ul>
      <AiComposer
        ref="composer"
        v-model="draft"
        v-model:period="period"
        :placeholder="t('ai.view.placeholder')"
        autofocus
        @submit="ask"
      />
      <p class="ai-hello__note">
        <template v-if="aiModel.off">{{ t('ai.view.off') }} <RouterLink to="/settings/ai">{{ t('ai.view.aiSettings') }}</RouterLink></template>
        <template v-else-if="aiModel.missing">{{ t('ai.view.noModel') }} <RouterLink to="/settings/ai">{{ t('ai.view.connect') }}</RouterLink></template>
        <template v-else>
          {{ t('ai.view.answeredBy') }} <RouterLink to="/settings/ai">{{ aiModel.name }}</RouterLink>
          <template v-if="aiModel.weak"> · {{ t('ai.view.weakModel', { quality: aiModel.quality.label.toLowerCase() }) }}</template>
          · {{ t('ai.view.demoNote') }}
        </template>
      </p>
    </section>

    <!-- Conversation -->
    <template v-else>
      <div class="ai-thread" aria-live="polite">
        <template v-for="m in messages" :key="m.id">
          <div v-if="m.role === 'user'" class="ai-msg is-user">
            <p>{{ m.text }}</p>
          </div>
          <div v-else class="ai-msg is-assistant">
            <AiReasoning :msg="m" />
            <AiAnswer v-if="m.visible" :msg="m" @ask="ask" />
            <p v-else-if="m.status === 'stopped'" class="ai-msg__stopped">{{ t('ai.stopped') }}</p>
          </div>
        </template>
      </div>

      <div class="ai-dock">
        <AiComposer
          ref="composer"
          v-model="draft"
          v-model:period="period"
          :busy="busy"
          :placeholder="t('ai.view.followUp')"
          @submit="ask"
          @stop="stop"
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

.ai-switch__label {
  padding: 6px 10px 4px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.ai-switch__list {
  max-height: 320px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}

.ai-switch__item {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
  transition: background 0.12s;
}

.ai-switch__item:hover,
.ai-switch__item.is-current {
  background: var(--hover-bg);
}

.ai-switch__title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ai-switch__item small {
  font-size: 11.5px;
  color: var(--color-ash-gray);
  white-space: nowrap;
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
  background: linear-gradient(to bottom, rgb(255 255 255 / 0), var(--color-paper-white) 28%);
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
