<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { ArrowUp, AtSign, Clock3, Square, X } from 'lucide-vue-next'
import { useClickOutside } from '@/composables/useClickOutside'
import { useMentions } from '@backend/ai'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// Question field: grows as you type, Enter sends, Shift+Enter adds a new line.
// @ mentions a host, container or service (suggestions as you type),
// the clock picks the period to look at. While the assistant writes, the button stops the answer.
const text = defineModel({ type: String, default: '' })
const period = defineModel('period', { type: String, default: null })
const props = defineProps({
  busy: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false }, // you can type but not send
  placeholder: { type: String, default: () => t('ai.composer.placeholder') },
  autofocus: { type: Boolean, default: false },
})
const emit = defineEmits(['submit', 'stop'])

const PERIODS = ['1h', '6h', '24h', '7d'].map((key) => ({ key, label: t(`ai.composer.periods.${key}`) }))

const root = ref(null)
const area = ref(null)
const panel = ref(null) // 'mention' | 'period' | null
const active = ref(0)
const options = useMentions()
const MAX = 4000 // the hub accepts this many characters

// ——— Field height ———
function fit() {
  const el = area.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${Math.min(220, el.scrollHeight)}px`
}
watch(text, () => nextTick(fit))
onMounted(() => {
  fit()
  if (props.autofocus) area.value?.focus()
})

// ——— Mentions: the word after the last @ before the cursor ———
const mentionQuery = ref(null)
function readMention() {
  const el = area.value
  const before = text.value.slice(0, el.selectionStart)
  const m = before.match(/@([\w.-]*)$/)
  mentionQuery.value = m ? m[1] : null
  if (m) {
    panel.value = 'mention'
    active.value = 0
  } else if (panel.value === 'mention') panel.value = null
}

const mentions = computed(() => {
  const q = normalize(mentionQuery.value ?? '')
  return options.value.filter((o) => normalize(o.value).includes(q)).slice(0, 8)
})

function insertMention(opt) {
  const el = area.value
  const caret = el.selectionStart
  const before = text.value.slice(0, caret).replace(/@[\w.-]*$/, `@${opt.value} `)
  text.value = before + text.value.slice(caret)
  panel.value = null
  nextTick(() => {
    el.focus()
    el.setSelectionRange(before.length, before.length)
  })
}

function openMention() {
  const el = area.value
  const caret = el.selectionStart ?? text.value.length
  const pad = caret && !/\s$/.test(text.value.slice(0, caret)) ? ' @' : '@'
  text.value = text.value.slice(0, caret) + pad + text.value.slice(caret)
  nextTick(() => {
    el.focus()
    el.setSelectionRange(caret + pad.length, caret + pad.length)
    readMention()
  })
}

function onKey(e) {
  if (panel.value === 'mention' && mentions.value.length) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const n = mentions.value.length
      active.value = (active.value + (e.key === 'ArrowDown' ? 1 : n - 1)) % n
      return
    }
    if (e.key === 'Enter' || e.key === 'Tab') {
      e.preventDefault()
      insertMention(mentions.value[active.value])
      return
    }
  }
  if (e.key === 'Escape' && panel.value) {
    e.preventDefault()
    panel.value = null
    return
  }
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    submit()
  }
}

function submit() {
  if (props.busy || props.disabled || !text.value.trim()) return
  emit('submit', text.value)
}

const periodLabel = computed(() => PERIODS.find((p) => p.key === period.value)?.label)
useClickOutside([root], () => (panel.value = null))

defineExpose({ focus: () => area.value?.focus() })
</script>

<template>
  <div ref="root" class="ai-composer" @click.self="area?.focus()">
    <textarea
      ref="area"
      v-model="text"
      rows="1"
      :maxlength="MAX"
      :placeholder="placeholder"
      :aria-label="t('ai.composer.inputLabel')"
      @keydown="onKey"
      @input="readMention"
      @click="readMention"
    />

    <div class="ai-composer__bar">
      <button type="button" class="ai-composer__tool" :title="t('ai.composer.mentionTitle')" :aria-label="t('ai.composer.mention')" @click="openMention">
        <AtSign :size="15" />
      </button>
      <button
        type="button"
        class="ai-composer__tool"
        :class="{ 'is-on': period }"
        :title="t('ai.composer.period')"
        :aria-label="t('ai.composer.choosePeriod')"
        :aria-expanded="panel === 'period'"
        @click="panel = panel === 'period' ? null : 'period'"
      >
        <Clock3 :size="15" />
      </button>
      <span v-if="period" class="ai-composer__chip">
        {{ periodLabel }}
        <button type="button" :aria-label="t('ai.composer.clearPeriod')" @click="period = null"><X :size="11" /></button>
      </span>

      <button
        v-if="busy"
        type="button"
        class="ai-composer__send"
        :title="t('ai.composer.stop')"
        :aria-label="t('ai.composer.stopAnswer')"
        @click="emit('stop')"
      >
        <Square :size="11" fill="currentColor" />
      </button>
      <button
        v-else
        type="button"
        class="ai-composer__send"
        :disabled="disabled || !text.trim()"
        :title="t('ai.composer.sendTitle')"
        :aria-label="t('ai.composer.send')"
        @click="submit"
      >
        <ArrowUp :size="16" />
      </button>
    </div>

    <Transition name="ai-pop">
      <ul v-if="panel === 'mention' && mentions.length" class="ai-composer__panel" role="listbox" :aria-label="t('ai.composer.mentions')">
        <li v-for="(o, i) in mentions" :key="`${o.kind}:${o.value}`">
          <button
            type="button"
            role="option"
            :aria-selected="i === active"
            :class="{ 'is-active': i === active }"
            @mouseenter="active = i"
            @click="insertMention(o)"
          >
            <span>@{{ o.value }}</span>
            <small>{{ o.kind }}</small>
          </button>
        </li>
      </ul>
      <ul v-else-if="panel === 'period'" class="ai-composer__panel is-narrow" role="listbox" :aria-label="t('ai.composer.period')">
        <li v-for="p in PERIODS" :key="p.key">
          <button
            type="button"
            role="option"
            :aria-selected="period === p.key"
            :class="{ 'is-active': period === p.key }"
            @click="(period = p.key), (panel = null), area.focus()"
          >
            <span>{{ p.label }}</span>
          </button>
        </li>
      </ul>
    </Transition>
  </div>
</template>

<style scoped>
.ai-composer {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 12px 10px 16px;
  border-radius: 18px;
  background: var(--surface-card-mist);
  box-shadow: inset 0 0 0 1px rgb(var(--tone) / 0.03);
  cursor: text;
  transition: box-shadow 0.2s, background 0.2s;
}

.ai-composer:focus-within {
  background: var(--line-soft);
}

textarea {
  width: 100%;
  min-height: 24px;
  padding: 0;
  border: 0;
  resize: none;
  outline: none;
  font: inherit;
  font-size: 14px;
  line-height: 1.55;
  color: var(--color-ink-black);
  background: transparent;
}

textarea::placeholder {
  color: var(--color-ash-gray);
}

.ai-composer__bar {
  display: flex;
  align-items: center;
  gap: 2px;
}

.ai-composer__tool {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 9999px;
  color: var(--color-slate-gray);
  transition: background 0.15s, color 0.15s;
}

.ai-composer__tool:hover,
.ai-composer__tool.is-on {
  color: var(--color-ink-black);
  background: rgb(var(--tone) / 0.05);
}

.ai-composer__chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  margin-left: 4px;
  padding: 0 4px 0 10px;
  border-radius: 9999px;
  font-size: 12px;
  background: var(--color-paper-white);
}

.ai-composer__chip button {
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  color: var(--color-ash-gray);
}

.ai-composer__chip button:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.ai-composer__send {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  margin-left: auto;
  border-radius: 50%;
  color: var(--color-paper-white);
  background: var(--color-ink-black);
  transition: opacity 0.15s, transform 0.15s var(--ease-out);
}

.ai-composer__send:hover:not(:disabled) {
  transform: scale(1.05);
}

.ai-composer__send:disabled {
  opacity: 0.25;
  cursor: default;
}

.ai-composer__panel {
  position: absolute;
  bottom: calc(100% + 8px);
  left: 8px;
  z-index: 30;
  width: 300px;
  max-width: calc(100% - 16px);
  margin: 0;
  padding: 6px;
  list-style: none;
  border-radius: 14px;
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle-2);
}

.ai-composer__panel.is-narrow {
  width: 220px;
}

.ai-composer__panel button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
  height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
}

.ai-composer__panel button.is-active {
  background: var(--hover-bg);
}

.ai-composer__panel small {
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.ai-pop-enter-active {
  transition: opacity 0.15s ease, transform 0.2s var(--ease-out);
}

.ai-pop-leave-active {
  transition: opacity 0.1s ease;
}

.ai-pop-enter-from,
.ai-pop-leave-to {
  opacity: 0;
  transform: translateY(4px);
}
</style>
