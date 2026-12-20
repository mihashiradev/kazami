<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ArrowDown, Pause, Play, Search, WrapText } from 'lucide-vue-next'
import { isStreaming, logHistory, nextLog } from '@/lib/logs'
import { normalize, num } from '@/lib/format'
import { localeTag, t } from '@/i18n'

// Container logs: live stream, level filter, search with highlighting.
// Scrolling up pauses autoscroll, new lines pile up in a counter.
const props = defineProps({
  container: { type: Object, required: true },
  live: { type: Boolean, default: true },
})

const MAX = 600
const lines = ref(logHistory(props.container))
const levels = ref(new Set(['error', 'warn', 'info', 'debug']))
const query = ref('')
const wrap = ref(true)
const follow = ref(true)
const paused = ref(false)
const unseen = ref(0)
const scroller = ref(null)

const LEVELS = [
  { id: 'error', label: t('logs.level.error') },
  { id: 'warn', label: t('logs.level.warn') },
  { id: 'info', label: t('logs.level.info') },
  { id: 'debug', label: t('logs.level.debug') },
]

const counts = computed(() => {
  const c = { error: 0, warn: 0, info: 0, debug: 0 }
  for (const l of lines.value) c[l.level]++
  return c
})

function toggleLevel(id) {
  const next = new Set(levels.value)
  if (next.has(id) && next.size > 1) next.delete(id)
  else next.add(id)
  levels.value = next
}

const q = computed(() => normalize(query.value.trim()))
const shown = computed(() =>
  lines.value.filter((l) => levels.value.has(l.level) && (!q.value || normalize(l.msg).includes(q.value))),
)

// Splits a line into parts to highlight matches (without v-html)
function parts(msg) {
  if (!q.value) return [{ text: msg }]
  const out = []
  const low = normalize(msg)
  let i = 0
  while (i < msg.length) {
    const at = low.indexOf(q.value, i)
    if (at < 0) {
      out.push({ text: msg.slice(i) })
      break
    }
    if (at > i) out.push({ text: msg.slice(i, at) })
    out.push({ text: msg.slice(at, at + q.value.length), hit: true })
    i = at + q.value.length
  }
  return out
}

const time = (d) => d.toLocaleTimeString(localeTag(), { hour: '2-digit', minute: '2-digit', second: '2-digit' })
const day = (d) => d.toLocaleDateString(localeTag(), { day: 'numeric', month: 'short' })

function toBottom(smooth = false) {
  const el = scroller.value
  if (el) el.scrollTo({ top: el.scrollHeight, behavior: smooth ? 'smooth' : 'auto' })
}

function onScroll() {
  const el = scroller.value
  if (!el) return
  const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 24
  follow.value = atBottom
  if (atBottom) unseen.value = 0
}

function jump() {
  follow.value = true
  unseen.value = 0
  toBottom(true)
}

const streaming = computed(() => props.live && !paused.value && isStreaming(props.container))

let timer
function schedule() {
  clearTimeout(timer)
  timer = setTimeout(push, 700 + Math.random() * 1600)
}

function push() {
  if (streaming.value && !document.hidden) {
    const line = nextLog(props.container)
    lines.value = [...lines.value.slice(-(MAX - 1)), line]
    if (follow.value) nextTick(() => toBottom())
    else if (levels.value.has(line.level)) unseen.value++
  }
  schedule()
}

watch(shown, () => follow.value && nextTick(() => toBottom()))
onMounted(() => {
  toBottom()
  schedule()
})
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <section class="logs" :aria-label="t('logs.viewer.aria')">
    <div class="logs__bar">
      <div class="logs__levels" role="group" :aria-label="t('logs.viewer.levels')">
        <button
          v-for="l in LEVELS"
          :key="l.id"
          type="button"
          class="logs__level"
          :class="[`is-${l.id}`, { 'is-on': levels.has(l.id) }]"
          :aria-pressed="levels.has(l.id)"
          @click="toggleLevel(l.id)"
        >
          <span class="logs__swatch" />
          {{ l.label }}
          <span class="tnum">{{ num(counts[l.id]) }}</span>
        </button>
      </div>

      <label class="logs__search">
        <Search :size="14" aria-hidden="true" />
        <input v-model="query" :placeholder="t('logs.search')" spellcheck="false" :aria-label="t('logs.search')" />
        <span v-if="q" class="tnum">{{ shown.length }}</span>
      </label>

      <div class="logs__actions">
        <button type="button" class="logs__icon" :class="{ 'is-on': wrap }" :aria-pressed="wrap" :title="t('logs.viewer.wrap')" @click="wrap = !wrap">
          <WrapText :size="15" />
        </button>
        <button
          v-if="isStreaming(container)"
          type="button"
          class="logs__live"
          :class="{ 'is-paused': paused || !live }"
          @click="paused = !paused"
        >
          <Transition name="logs-ico" mode="out-in">
            <Pause v-if="!paused" key="p" :size="13" />
            <Play v-else key="r" :size="13" />
          </Transition>
          {{ paused ? t('logs.viewer.paused') : live ? t('logs.viewer.live') : t('logs.viewer.refreshOff') }}
        </button>
        <span v-else class="logs__stopped">{{ t('logs.viewer.stopped') }}</span>
      </div>
    </div>

    <div class="logs__body">
      <div ref="scroller" class="logs__scroll" :class="{ 'is-wrap': wrap }" tabindex="0" @scroll.passive="onScroll">
        <div v-if="!shown.length" class="logs__empty">{{ t('logs.viewer.empty') }}</div>
        <template v-for="(l, i) in shown" :key="l.id">
          <div v-if="i === 0 || day(l.ts) !== day(shown[i - 1].ts)" class="logs__day">{{ day(l.ts) }}</div>
          <div class="logs__line" :class="`is-${l.level}`">
            <span class="logs__ts tnum">{{ time(l.ts) }}</span>
            <span class="logs__lvl">{{ l.level }}</span>
            <span class="logs__msg"><template v-for="(p, k) in parts(l.msg)" :key="k"><mark v-if="p.hit">{{ p.text }}</mark><template v-else>{{ p.text }}</template></template></span>
          </div>
        </template>
      </div>

      <Transition name="logs-jump">
        <button v-if="!follow" type="button" class="logs__jump" @click="jump">
          <ArrowDown :size="14" />
          {{ unseen ? t('logs.viewer.newLines', { n: unseen }) : t('logs.viewer.toLatest') }}
        </button>
      </Transition>
    </div>
  </section>
</template>

<style scoped>
.logs {
  --log-bg: #17191c;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border-radius: var(--radius-card);
  color: #d9dadf;
  background: var(--log-bg);
}

.logs__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  padding: 10px 12px;
  border-bottom: 1px solid rgb(255 255 255 / 0.07);
}

.logs__levels {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.logs__level {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px;
  border-radius: 9999px;
  font-size: 12px;
  color: #7d808a;
  transition: background 0.15s, color 0.15s;
}

.logs__level:hover {
  background: rgb(255 255 255 / 0.06);
}

.logs__level.is-on {
  color: #e9eaee;
  background: rgb(255 255 255 / 0.09);
}

.logs__level .tnum {
  color: #7d808a;
}

.logs__swatch {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: currentColor;
  opacity: 0.4;
}

.logs__level.is-on .logs__swatch {
  opacity: 1;
}

.logs__level.is-error.is-on .logs__swatch {
  background: #f0806d;
}

.logs__level.is-warn.is-on .logs__swatch {
  background: #f0b25e;
}

.logs__level.is-info.is-on .logs__swatch {
  background: #8cb4ef;
}

.logs__level.is-debug.is-on .logs__swatch {
  background: #8a8d96;
}

.logs__search {
  flex: 1 1 200px;
  max-width: 320px;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 30px;
  padding: 0 10px;
  border-radius: 9999px;
  color: #7d808a;
  background: rgb(255 255 255 / 0.06);
  box-shadow: inset 0 0 0 1px transparent;
  transition: box-shadow 0.15s;
}

.logs__search:focus-within {
  box-shadow: inset 0 0 0 1px rgb(255 255 255 / 0.3);
}

.logs__search input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  font-size: 12.5px;
  color: #e9eaee;
  background: transparent;
}

.logs__search input::placeholder {
  color: #6c6f78;
}

.logs__search span {
  font-size: 11.5px;
}

.logs__actions {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
}

.logs__icon {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 9999px;
  color: #7d808a;
  transition: background 0.15s, color 0.15s;
}

.logs__icon:hover,
.logs__icon.is-on {
  color: #e9eaee;
  background: rgb(255 255 255 / 0.08);
}

.logs__live {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 12px;
  border-radius: 9999px;
  font-size: 12px;
  color: #8fd3a5;
  background: rgb(63 154 98 / 0.16);
  transition: background 0.15s, color 0.15s;
}

.logs__live.is-paused {
  color: #b3b5bc;
  background: rgb(255 255 255 / 0.08);
}

.logs__stopped {
  font-size: 12px;
  color: #7d808a;
}

.logs__body {
  position: relative;
}

.logs__scroll {
  height: 460px;
  overflow: auto;
  padding: 8px 0 12px;
  font-family: ui-monospace, 'SF Mono', 'Cascadia Code', Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.6;
  outline: none;
  scrollbar-color: rgb(255 255 255 / 0.2) transparent;
}

.logs__day {
  position: sticky;
  top: -8px;
  z-index: 1;
  padding: 4px 16px;
  font-family: var(--font-ui);
  font-size: 11px;
  color: #7d808a;
  background: var(--log-bg);
}

.logs__line {
  display: grid;
  grid-template-columns: 64px 44px minmax(0, 1fr);
  gap: 12px;
  padding: 1px 16px;
  white-space: pre;
}

.logs__line:hover {
  background: rgb(255 255 255 / 0.04);
}

.is-wrap .logs__line {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.logs__ts {
  color: #6c6f78;
}

.logs__lvl {
  font-size: 11px;
  text-transform: lowercase;
  color: #8cb4ef;
}

.logs__line.is-error {
  background: rgb(204 74 54 / 0.1);
}

.logs__line.is-error .logs__lvl,
.logs__line.is-error .logs__msg {
  color: #f0a093;
}

.logs__line.is-warn .logs__lvl {
  color: #f0b25e;
}

.logs__line.is-debug .logs__lvl,
.logs__line.is-debug .logs__msg {
  color: #8a8d96;
}

.logs__msg mark {
  border-radius: 3px;
  color: var(--log-bg);
  background: #f2d27a;
}

.logs__empty {
  padding: 40px 16px;
  font-family: var(--font-ui);
  font-size: 13px;
  color: #7d808a;
}

.logs__jump {
  position: absolute;
  bottom: 14px;
  left: 50%;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 14px;
  border-radius: 9999px;
  font-size: 12.5px;
  color: var(--color-ink-black);
  background: var(--color-paper-white);
  box-shadow: 0 6px 20px rgb(0 0 0 / 0.35);
  transform: translateX(-50%);
}

.logs-jump-enter-active,
.logs-jump-leave-active {
  transition: opacity 0.18s, transform 0.25s var(--ease-out);
}

.logs-jump-enter-from,
.logs-jump-leave-to {
  opacity: 0;
  transform: translate(-50%, 8px);
}

.logs-ico-enter-active,
.logs-ico-leave-active {
  transition: opacity 0.1s;
}

.logs-ico-enter-from,
.logs-ico-leave-to {
  opacity: 0;
}

@media (max-width: 639.98px) {
  .logs__scroll {
    height: 380px;
    font-size: 11.5px;
  }

  .logs__line {
    grid-template-columns: 58px minmax(0, 1fr);
    gap: 2px 10px;
  }

  .logs__lvl {
    display: none;
  }

  .logs__search {
    max-width: none;
    flex-basis: 100%;
    order: 3;
  }
}
</style>
