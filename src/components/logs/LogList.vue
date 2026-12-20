<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useElementSize } from '@/composables/useElementSize'
import { highlightParts } from '@/lib/highlight'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// List of lines with virtual scrolling: only the visible lines are in the DOM,
// so thousands of lines scroll as easily as ten.
// A line takes one row; full text, fields and context are in the details panel.
// Keyboard: ↑/↓ for the adjacent line, Esc to close the details.
const props = defineProps({
  lines: { type: Array, required: true },
  tokens: { type: Array, default: () => [] },
  selectedId: { type: String, default: null },
})
const emit = defineEmits(['select'])

const ROW = 30
// The 12-hour format ("10:57:36 PM") is wider than the 24-hour one, so a narrow feed needs a wider column
const TIME_W = stamp(new Date().setHours(22, 0, 0, 0), { sec: true }).length > 8 ? '94px' : '66px'
const OVERSCAN = 12
const box = ref(null)
const { height } = useElementSize(box)
const scrollTop = ref(0)

const range = computed(() => {
  const first = Math.max(0, Math.floor(scrollTop.value / ROW) - OVERSCAN)
  const last = Math.min(props.lines.length, Math.ceil((scrollTop.value + height.value) / ROW) + OVERSCAN)
  return { first, last }
})
const visible = computed(() =>
  props.lines.slice(range.value.first, range.value.last).map((line, k) => ({ line, top: (range.value.first + k) * ROW })),
)

// A new query goes back to the start (the freshest lines)
watch(
  () => props.lines,
  () => {
    if (box.value) box.value.scrollTop = 0
    scrollTop.value = 0
  },
)

function onKey(e) {
  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
  e.preventDefault()
  const at = props.lines.findIndex((l) => l.id === props.selectedId)
  const next = Math.max(0, Math.min(props.lines.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1)))
  const line = props.lines[next]
  if (!line) return
  emit('select', line)
  nextTick(() => {
    const el = box.value
    const top = next * ROW
    if (top < el.scrollTop) el.scrollTop = top
    else if (top + ROW > el.scrollTop + el.clientHeight) el.scrollTop = top + ROW - el.clientHeight
  })
}

const source = (l) => (l.src.host ? `${l.src.host} · ${l.src.name}` : `${l.src.name} · ${l.src.via}`)
</script>

<template>
  <div
    ref="box"
    class="log-list"
    :style="{ '--log-time-w': TIME_W }"
    tabindex="0"
    role="list"
    :aria-label="t('logs.list.aria')"
    @scroll="scrollTop = $event.target.scrollTop"
    @keydown="onKey"
  >
    <div class="log-list__space" :style="{ height: `${lines.length * ROW}px` }">
      <button
        v-for="{ line, top } in visible"
        :key="line.id"
        type="button"
        role="listitem"
        class="log-row"
        :class="[`is-${line.level}`, { 'is-selected': line.id === selectedId }]"
        :style="{ transform: `translateY(${top}px)` }"
        tabindex="-1"
        @click="emit('select', line)"
      >
        <span class="log-row__time tnum">{{ stamp(line.ts, { sec: true }) }}</span>
        <span class="log-row__level">{{ line.level }}</span>
        <span class="log-row__src" :title="source(line)">{{ source(line) }}</span>
        <span class="log-row__msg">
          <template v-for="(p, k) in highlightParts(line.msg, tokens)" :key="k">
            <mark v-if="p.hit">{{ p.text }}</mark>
            <template v-else>{{ p.text }}</template>
          </template>
        </span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.log-list {
  position: relative;
  height: 100%;
  overflow-y: auto;
  overscroll-behavior: contain;
  outline: none;
  font-family: ui-monospace, 'SF Mono', 'JetBrains Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.log-list:focus-visible {
  box-shadow: inset 0 0 0 2px rgb(23 25 28 / 0.15);
}

.log-list__space {
  position: relative;
}

.log-row {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  display: grid;
  grid-template-columns: 120px 44px minmax(120px, 210px) minmax(0, 1fr);
  align-items: center;
  gap: 12px;
  height: 30px;
  padding: 0 14px 0 12px;
  border-left: 2px solid transparent;
  font: inherit;
  text-align: left;
  white-space: nowrap;
  color: var(--color-ink-soft);
  transition: background 0.1s;
}

.log-row:hover {
  background: rgb(255 255 255 / 0.7);
}

.log-row.is-selected {
  background: var(--color-paper-white);
  border-left-color: var(--color-ink-black);
}

.log-row.is-error {
  background: rgb(204 74 54 / 0.06);
  border-left-color: var(--status-crit);
}

.log-row.is-error.is-selected {
  background: rgb(204 74 54 / 0.12);
}

.log-row__time {
  color: var(--color-ash-gray);
}

.log-row__level {
  font-size: 11px;
  color: var(--color-ash-gray);
}

.is-error .log-row__level { color: var(--status-crit); }
.is-warn .log-row__level { color: var(--status-warn); }

.log-row__src {
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.log-row__msg {
  overflow: hidden;
  text-overflow: ellipsis;
}

.is-error .log-row__msg {
  color: #8f2f21;
}

.is-debug .log-row__msg {
  color: var(--color-slate-gray);
}

mark {
  padding: 0 1px;
  border-radius: 3px;
  color: inherit;
  background: #ffe28a;
}

@container (max-width: 620px) {
  .log-row {
    grid-template-columns: var(--log-time-w, 66px) 38px minmax(0, 1fr);
    gap: 8px;
  }

  .log-row__src {
    display: none;
  }
}
</style>
