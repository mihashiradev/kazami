<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { ChevronRight, CircleAlert } from 'lucide-vue-next'
import { useElementSize } from '@/composables/useElementSize'
import { normalize } from '@/lib/format'
import { openSpans, spanText, tickText, timeTicks } from '@/lib/traces'
import { t } from '@/i18n'

// The request path: the span tree on the left, when each began and how long it took on the right. Only visible rows are in the DOM,
// so a trace of thousands of spans scrolls just as easily. The whole trace is on top: dragging over it zooms in.
// Keyboard: ↑/↓ — neighbouring span, ←/→ — collapse and expand.
const props = defineProps({
  trace: { type: Object, required: true }, // { took, spans }
  colors: { type: Map, required: true },
  text: { type: String, default: '' }, // searched for: the other spans are paler
})
const selected = defineModel({ type: String, default: '' })

const ROW = 34
const OVERSCAN = 10
const box = ref(null)
const { height } = useElementSize(box)
const scrollTop = ref(0)
const folded = ref(new Set())
watch(() => props.trace.id, () => {
  folded.value = new Set()
  view.value = null
})

const spans = computed(() => props.trace.spans)
const parents = computed(() => new Set(spans.value.filter((s, i) => (spans.value[i + 1]?.depth ?? 0) > s.depth).map((s) => s.id)))
const shown = computed(() => openSpans(spans.value, folded.value))
const total = computed(() => Math.max(1, props.trace.took))

// ——— What part of the time is on screen ———
const view = ref(null) // { from, to } in nanoseconds, null — the whole trace
const from = computed(() => view.value?.from ?? 0)
const to = computed(() => view.value?.to ?? total.value)
const shareOf = (ns) => (ns - from.value) / (to.value - from.value)
const scale = ref(null)
const { width } = useElementSize(scale)
const ticks = computed(() => timeTicks(from.value, to.value, Math.max(2, Math.floor(width.value / 90))).map((ns) => ({ ns, left: `${shareOf(ns) * 100}%`, text: tickText(ns) })).filter((x) => shareOf(x.ns) < 0.94))

const needle = computed(() => normalize(props.text.trim()))
const matches = (s) => [s.name, s.service, s.message, ...s.attrs.flat()].some((x) => x && normalize(String(x)).includes(needle.value))
const found = computed(() => (needle.value ? new Set(spans.value.filter(matches).map((s) => s.id)) : null))

const range = computed(() => ({ first: Math.max(0, Math.floor(scrollTop.value / ROW) - OVERSCAN), last: Math.min(shown.value.length, Math.ceil((scrollTop.value + height.value) / ROW) + OVERSCAN) }))
const rows = computed(() =>
  shown.value.slice(range.value.first, range.value.last).map((s, k) => {
    const [a, b] = [shareOf(s.offset), shareOf(s.offset + s.took)]
    const [left, right] = [Math.max(0, Math.min(1, a)), Math.max(0, Math.min(1, b))]
    return {
      s, top: (range.value.first + k) * ROW, bad: s.status === 'error', color: props.colors.get(s.service),
      left: `${left * 100}%`, width: `${Math.max(0, right - left) * 100}%`, out: b < 0 || a > 1,
      // The label goes where there is room: right of the bar, left of it or inside
      label: right < 0.82 ? 'after' : left > 0.18 ? 'before' : 'inside',
      dots: s.events.map((e) => shareOf(e.offset)).filter((x) => x >= 0 && x <= 1).slice(0, 50),
    }
  }),
)

function toggle(s) {
  const next = new Set(folded.value)
  next.has(s.id) ? next.delete(s.id) : next.add(s.id)
  folded.value = next
}
function onKey(e) {
  const at = shown.value.findIndex((s) => s.id === selected.value)
  const now = shown.value[at]
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') selected.value = shown.value[Math.max(0, Math.min(shown.value.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1)))]?.id ?? selected.value
  else if (e.key === 'ArrowLeft' && now && parents.value.has(now.id) && !folded.value.has(now.id)) toggle(now)
  else if (e.key === 'ArrowRight' && now && folded.value.has(now.id)) toggle(now)
  else return
  e.preventDefault()
}

/** The selected span must be visible: expand what is above it and bring the list to it */
watch([selected, () => props.trace.id], () => {
  const at = spans.value.findIndex((s) => s.id === selected.value)
  if (at < 0) return
  const next = new Set(folded.value)
  for (let i = at, depth = spans.value[at].depth; i >= 0 && depth > 0; i--) {
    if (spans.value[i].depth >= depth) continue
    next.delete(spans.value[i].id)
    depth = spans.value[i].depth
  }
  if (next.size !== folded.value.size) folded.value = next
  nextTick(() => {
    const el = box.value
    if (!el) return
    const top = shown.value.findIndex((s) => s.id === selected.value) * ROW
    if (top < el.scrollTop) el.scrollTop = top
    else if (top + ROW > el.scrollTop + el.clientHeight) el.scrollTop = top + ROW - el.clientHeight
  })
}, { immediate: true, flush: 'post' })

// ——— The whole trace ———
const MAP = 40
const map = ref(null)
/** A line per span; each color has one shape, so thousands of spans are drawn at once */
const paths = computed(() => {
  const list = spans.value
  const h = Math.min(4, (MAP - 6) / list.length)
  const out = new Map()
  list.forEach((s, i) => {
    const color = s.status === 'error' ? 'var(--status-crit)' : props.colors.get(s.service)
    const x = (s.offset / total.value) * 1000
    const y = 3 + ((MAP - 6 - h) * i) / Math.max(1, list.length - 1)
    out.set(color, `${out.get(color) ?? ''}M${x.toFixed(1)} ${(y + h / 2).toFixed(1)}h${Math.max(1.5, (s.took / total.value) * 1000).toFixed(1)}`)
  })
  return { h: Math.max(0.8, h * 0.7), list: [...out].map(([color, d]) => ({ color, d })) }
})
let drag = null
const nsAt = (e) => {
  const r = map.value.getBoundingClientRect()
  return Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * total.value
}
function onDown(e) {
  if (e.button !== 0) return
  drag = nsAt(e)
  e.currentTarget.setPointerCapture(e.pointerId)
}
function onMove(e) {
  if (drag == null) return
  const now = nsAt(e)
  if (Math.abs(now - drag) > total.value / 200) view.value = { from: Math.min(drag, now), to: Math.max(drag, now) }
}
</script>

<template>
  <div class="wf">
    <div class="wf__top">
      <div class="wf__left">
        <slot />
      </div>
      <div ref="map" class="wf__map" :title="t('traces.one.mapHint')" @pointerdown="onDown" @pointermove="onMove" @pointerup="drag = null" @pointercancel="drag = null" @dblclick="view = null">
        <svg viewBox="0 0 1000 40" preserveAspectRatio="none" aria-hidden="true">
          <path v-for="p in paths.list" :key="p.color" :d="p.d" :stroke="p.color" :stroke-width="paths.h" vector-effect="none" />
        </svg>
        <template v-if="view">
          <i :style="{ left: 0, width: `${(view.from / total) * 100}%` }" />
          <i :style="{ right: 0, width: `${(1 - view.to / total) * 100}%` }" />
        </template>
      </div>
    </div>
    <div class="wf__axis">
      <span class="wf__left tnum">{{ view ? '' : t('traces.one.spansN', { n: trace.spans.length }, trace.spans.length) }}<button v-if="view" type="button" @click="view = null">{{ t('traces.one.whole') }}</button></span>
      <div ref="scale" class="wf__scale tnum"><span v-for="k in ticks" :key="k.ns" :style="{ left: k.left }">{{ k.text }}</span></div>
    </div>
    <div ref="box" class="wf__box" :style="{ height: `${shown.length * ROW}px` }" tabindex="0" role="tree" :aria-label="t('traces.one.tree')" @scroll="scrollTop = $event.target.scrollTop" @keydown="onKey">
      <div class="wf__space" :style="{ height: `${shown.length * ROW}px` }">
        <div class="wf__grid" aria-hidden="true"><span v-for="k in ticks" :key="k.ns" :style="{ left: k.left }" /></div>
        <div
          v-for="{ s, top, ...r } in rows"
          :key="s.id"
          class="wf__row"
          :class="{ 'is-on': s.id === selected, 'is-bad': r.bad, 'is-dim': found && !found.has(s.id) }"
          :style="{ transform: `translateY(${top}px)` }"
          role="treeitem"
          :aria-level="s.depth + 1"
          :aria-selected="s.id === selected"
          :aria-expanded="parents.has(s.id) ? !folded.has(s.id) : undefined"
          @click="selected = s.id"
        >
          <span class="wf__name" :style="{ paddingLeft: `${8 + Math.min(s.depth, 14) * 14}px` }" :title="`${s.service} · ${s.name}`">
            <button v-if="parents.has(s.id)" type="button" tabindex="-1" :class="{ 'is-open': !folded.has(s.id) }" :aria-label="t(folded.has(s.id) ? 'traces.one.unfold' : 'traces.one.fold')" @click.stop="toggle(s)"><ChevronRight :size="13" /></button>
            <span v-else class="wf__leaf" />
            <CircleAlert v-if="r.bad" :size="13" class="wf__alert" aria-hidden="true" />
            <i v-else :style="{ background: r.color }" aria-hidden="true" />
            <b>{{ s.name }}</b><small>{{ s.service }}</small>
          </span>
          <span class="wf__lane">
            <span v-if="!r.out" class="wf__bar" :style="{ left: r.left, width: r.width, background: r.color }" />
            <span v-for="(x, k) in r.dots" :key="k" class="wf__dot" :style="{ left: `${x * 100}%` }" />
            <span v-if="!r.out" class="wf__took tnum" :class="`is-${r.label}`" :style="r.label === 'before' ? { right: `calc(${100 - parseFloat(r.left)}% + 6px)` } : { left: r.label === 'after' ? `calc(${parseFloat(r.left) + parseFloat(r.width)}% + 6px)` : `calc(${r.left} + 8px)` }">{{ spanText(s.took) }}</span>
          </span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.wf {
  --left: clamp(200px, 36cqi, 460px);

  container-type: inline-size;
  padding: 14px 14px 10px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.wf__top,
.wf__axis {
  display: grid;
  grid-template-columns: var(--left) minmax(0, 1fr);
}

.wf__top {
  align-items: center;
}

.wf__left {
  min-width: 0;
  padding-right: 16px;
}

.wf__map {
  position: relative;
  height: 40px;
  margin-right: 10px;
  overflow: hidden;
  border-radius: 8px;
  background: rgb(var(--lift) / 0.55);
  cursor: ew-resize;
  touch-action: pan-y;
  user-select: none;
}

.wf__map svg {
  width: 100%;
  height: 100%;
}

.wf__map i {
  position: absolute;
  inset-block: 0;
  background: rgb(var(--tone) / 0.12);
}

.wf__axis {
  height: 26px;
  align-items: center;
  font-size: 11px;
  color: var(--color-ash-gray);
}

.wf__axis button {
  color: var(--color-slate-gray);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.wf__scale {
  position: relative;
  height: 14px;
  margin-right: 10px;
}

.wf__scale span {
  position: absolute;
  padding-left: 4px;
  white-space: nowrap;
}

.wf__box {
  position: relative;
  min-height: 34px;
  max-height: max(420px, calc(100vh - 330px));
  overflow: hidden auto;
  overscroll-behavior-y: auto;
  outline: none;
}

.wf__box:focus-visible {
  border-radius: 8px;
  box-shadow: inset 0 0 0 2px rgb(var(--tone) / 0.15);
}

.wf__space {
  position: relative;
}

.wf__grid {
  position: absolute;
  inset: 0 10px 0 var(--left);
}

.wf__grid span {
  position: absolute;
  inset-block: 0;
  width: 1px;
  background: var(--line);
}

.wf__row {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  display: grid;
  grid-template-columns: var(--left) minmax(0, 1fr);
  align-items: center;
  height: 34px;
  border-radius: 8px;
  font-size: 13px;
  cursor: pointer;
}

.wf__row:hover {
  background: rgb(var(--tone) / 0.035);
}

.wf__row.is-on {
  background: rgb(var(--tone) / 0.07);
}

.wf__row.is-dim {
  opacity: 0.35;
}

.wf__name {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  padding-right: 12px;
}

.wf__name button,
.wf__leaf {
  display: grid;
  flex: none;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: 5px;
  color: var(--color-ash-gray);
}

.wf__name button:hover {
  color: var(--color-ink-black);
  background: rgb(var(--tone) / 0.08);
}

.wf__name button svg {
  transition: transform 0.15s;
}

.wf__name button.is-open svg {
  transform: rotate(90deg);
}

.wf__name i {
  flex: none;
  width: 8px;
  height: 8px;
  margin: 0 2px;
  border-radius: 3px;
}

.wf__alert {
  flex: none;
  color: var(--status-crit);
}

.wf__name b {
  overflow: hidden;
  font-weight: 450;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.is-bad .wf__name b {
  color: var(--crit-text);
}

.wf__name small {
  flex: 0 1000 auto;
  overflow: hidden;
  min-width: 0;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-ash-gray);
}

.wf__lane {
  position: relative;
  height: 100%;
  margin-right: 10px;
}

.wf__bar {
  position: absolute;
  top: 11px;
  height: 12px;
  min-width: 2px;
  border-radius: 3px;
}

.is-bad .wf__bar {
  outline: 1.5px solid var(--status-crit);
  outline-offset: 1px;
}

.wf__dot {
  position: absolute;
  top: 6px;
  width: 5px;
  height: 5px;
  margin-left: -2.5px;
  border-radius: 50%;
  background: var(--color-ink-black);
  box-shadow: 0 0 0 1.5px var(--surface-card-mist);
}

.is-bad .wf__dot {
  background: var(--status-crit);
}

.wf__took {
  position: absolute;
  top: 10px;
  font-size: 11.5px;
  line-height: 14px;
  white-space: nowrap;
  color: var(--color-slate-gray);
}

.wf__took.is-inside {
  padding: 0 5px;
  border-radius: 4px;
  color: var(--color-ink-black);
  background: rgb(var(--lift) / 0.88);
}

@container (max-width: 620px) {
  .wf__top,
  .wf__axis,
  .wf__row {
    grid-template-columns: minmax(0, 1fr) 38%;
  }

  .wf__grid {
    inset-inline-start: 62%;
  }

  .wf__name small {
    display: none;
  }

  .wf__top {
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
  }

  .wf__left {
    padding-right: 0;
  }

  .wf__map {
    margin-right: 0;
  }
}
</style>
