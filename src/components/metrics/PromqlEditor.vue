<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useMetrics } from '@backend/metrics'
import { useElementSize } from '@/composables/useElementSize'
import { useLabels } from '@/composables/useLabels'
import { AGGREGATIONS, FUNCTIONS, RANGE_FUNCTIONS, tokenize } from '@/lib/promql/parse'
import { t } from '@/i18n'

// PromQL field: syntax highlighting and suggestions at the cursor position:
// metrics and functions, labels inside {…}, label values after =", windows after [.
// Tab or Enter inserts a suggestion, Ctrl/⌘+Enter runs, Esc hides.
const model = defineModel({ type: String, default: '' })
const props = defineProps({
  errorPos: { type: Number, default: null },
  placeholder: { type: String, default: () => t('metrics.editor.placeholder') },
})
const emit = defineEmits(['run'])

const { catalog } = useMetrics()
const labels = useLabels()
const known = computed(() => new Set(catalog.value.map((m) => m.name)))
const area = ref(null)
const open = ref(false)
const active = ref(0)
const caret = ref(0)

// ——— Highlighting ———
const KEYWORDS = new Set(['by', 'without', 'on', 'ignoring', 'bool', 'offset'])
const CALLS = new Set([...AGGREGATIONS, ...FUNCTIONS, ...RANGE_FUNCTIONS])

const highlighted = computed(() => {
  const src = model.value
  let toks
  try {
    toks = tokenize(src)
  } catch {
    return [{ text: src, cls: '' }]
  }
  const out = []
  let at = 0
  toks.forEach((tk, i) => {
    if (tk.type === 'eof') return
    if (tk.pos > at) out.push({ text: src.slice(at, tk.pos), cls: '' })
    let cls = tk.type
    if (tk.type === 'ident') {
      const nextTok = toks[i + 1]
      cls = KEYWORDS.has(tk.text) ? 'kw' : CALLS.has(tk.text) && nextTok?.text === '(' ? 'fn' : known.value.has(tk.text) ? 'metric' : 'label'
    }
    out.push({ text: tk.text, cls })
    at = tk.pos + tk.text.length
  })
  if (at < src.length) out.push({ text: src.slice(at), cls: '' })
  // A space at the end so the backdrop height matches the field
  out.push({ text: '\u200b', cls: '' })
  return out
})

// ——— Cursor context and suggestions ———
const metricsInQuery = computed(() => [...new Set(model.value.match(/[a-zA-Z_:][\w:]*/g) ?? [])].filter((w) => known.value.has(w)))

const context = computed(() => {
  const before = model.value.slice(0, caret.value)
  // Label value: label="pre…
  let m = /([a-zA-Z_]\w*)\s*(=~|!~|!=|=)\s*"([^"]*)$/.exec(before)
  if (m && openBrace(before) != null) {
    return { kind: 'value', metric: metricBefore(before), label: m[1], prefix: m[3] }
  }
  const brace = openBrace(before)
  if (brace != null) {
    m = /[{,]\s*([a-zA-Z_]*)$/.exec(before)
    if (m) return { kind: 'label', metric: metricBefore(before), prefix: m[1] }
    return null
  }
  if (/\[[\w]*$/.test(before)) return { kind: 'duration', prefix: /\[([\w]*)$/.exec(before)[1] }
  m = /\b(by|without|on|ignoring)\s*\(([^)]*)$/.exec(before)
  if (m) return { kind: 'grouping', prefix: /([a-zA-Z_]*)$/.exec(m[2])[1] }
  m = /([a-zA-Z_:][\w:]*)$/.exec(before)
  if (m) return { kind: 'word', prefix: m[1] }
  return null
})

function openBrace(before) {
  let depth = 0
  let inStr = false
  let pos = null
  for (let i = 0; i < before.length; i++) {
    const ch = before[i]
    if (ch === '"') inStr = !inStr
    if (inStr) continue
    if (ch === '{') {
      depth++
      pos = i
    } else if (ch === '}') depth--
  }
  return depth > 0 ? pos : null
}

function metricBefore(before) {
  const pos = openBrace(before)
  const m = /([a-zA-Z_:][\w:]*)\s*$/.exec(before.slice(0, pos))
  return m?.[1] ?? null
}

// Labels and values are requested when the cursor reaches them
watch(
  () => open.value && context.value,
  (c) => {
    if (!c) return
    if (c.kind === 'value' && c.metric) labels.loadValues(c.metric, c.label)
    else if (c.kind === 'label' && c.metric) labels.loadNames(c.metric)
    else if (c.kind === 'grouping' || c.kind === 'label') for (const m of metricsInQuery.value) labels.loadNames(m)
  },
)

const DURATIONS = ['5m', '15m', '1m', '30m', '1h', '6h', '1d']

const suggestions = computed(() => {
  const c = context.value
  if (!c) return []
  const p = c.prefix.toLowerCase()
  const starts = (s) => s.toLowerCase().includes(p)
  if (c.kind === 'value') {
    if (!c.metric) return []
    return labels
      .values(c.metric, c.label)
      .filter(starts)
      .slice(0, 12)
      .map((v) => ({ text: v, detail: c.label, insert: `${v}"`, replace: c.prefix.length }))
  }
  if (c.kind === 'label' || c.kind === 'grouping') {
    const names = c.kind === 'label' && c.metric ? labels.names(c.metric) : [...new Set(metricsInQuery.value.flatMap(labels.names))]
    return names
      .filter(starts)
      .map((l) => ({ text: l, detail: t('metrics.editor.label'), insert: c.kind === 'label' ? `${l}="` : l, replace: c.prefix.length }))
  }
  if (c.kind === 'duration') {
    return DURATIONS.filter(starts).map((d) => ({ text: d, detail: t('metrics.editor.window'), insert: `${d}]`, replace: c.prefix.length }))
  }
  if (c.kind === 'word') {
    if (p.length < 1) return []
    const byName = catalog.value.filter((m) => starts(m.name))
    // First the metrics whose name starts like this, then those with the word inside
    const metrics = [true, false].flatMap((first) => byName.filter((m) => m.name.toLowerCase().startsWith(p) === first)).slice(0, 10).map((m) => ({
      text: m.name,
      detail: m.type === 'counter' ? t('metrics.editor.counter') : t('metrics.editor.value'),
      help: m.help || undefined,
      insert: m.name,
      replace: c.prefix.length,
    }))
    const fns = [...AGGREGATIONS, ...RANGE_FUNCTIONS, ...FUNCTIONS]
      .filter((f) => f.startsWith(p))
      .map((f) => ({ text: `${f}()`, detail: AGGREGATIONS.includes(f) ? t('metrics.editor.aggregation') : t('metrics.editor.function'), insert: `${f}(`, replace: c.prefix.length }))
    const kws = ['by', 'without', 'on', 'ignoring'].filter((k) => k.startsWith(p)).map((k) => ({ text: k, detail: t('metrics.editor.grouping'), insert: `${k} (`, replace: c.prefix.length }))
    const all = [...fns, ...kws, ...metrics]
    // The word is already typed in full, no suggestion needed
    return all.length === 1 && all[0].insert === c.prefix ? [] : all.slice(0, 10)
  }
  return []
})

watch(suggestions, () => (active.value = 0))

function sync() {
  caret.value = area.value?.selectionStart ?? 0
  open.value = true
}

function accept(s) {
  const el = area.value
  const pos = caret.value
  const start = pos - s.replace
  const value = model.value
  // If the closing quote or bracket is already there, we do not duplicate it
  let insert = s.insert
  const tail = value.slice(pos)
  if (insert.endsWith('"') && tail.startsWith('"')) insert = insert.slice(0, -1)
  if (insert.endsWith(']') && tail.startsWith(']')) insert = insert.slice(0, -1)
  model.value = value.slice(0, start) + insert + tail
  const at = start + insert.length + (insert !== s.insert ? 1 : 0)
  nextTick(() => {
    el.focus()
    el.setSelectionRange(at, at)
    caret.value = at
    open.value = true
  })
}

function onKey(e) {
  const list = open.value ? suggestions.value : []
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
    e.preventDefault()
    open.value = false
    emit('run')
    return
  }
  if ((e.ctrlKey || e.metaKey) && e.code === 'Space') {
    e.preventDefault()
    sync()
    return
  }
  if (!list.length) {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      emit('run')
    }
    return
  }
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    active.value = (active.value + (e.key === 'ArrowDown' ? 1 : list.length - 1)) % list.length
  } else if (e.key === 'Tab' || e.key === 'Enter') {
    e.preventDefault()
    accept(list[active.value])
  } else if (e.key === 'Escape') {
    e.preventDefault()
    open.value = false
  }
}

// ——— Height by content ———
function fit() {
  const el = area.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${el.scrollHeight}px`
}
const { width } = useElementSize(area)
watch([model, width], () => nextTick(fit))
onMounted(fit)

const errorMark = computed(() => {
  if (props.errorPos == null) return null
  const src = model.value
  return { before: src.slice(0, props.errorPos), at: src.slice(props.errorPos, props.errorPos + 1) || ' ' }
})

defineExpose({ focus: () => area.value?.focus() })
</script>

<template>
  <div class="pq">
    <div class="pq__field">
      <pre class="pq__hl" aria-hidden="true"><span v-for="(p, i) in highlighted" :key="i" :class="p.cls && `t-${p.cls}`">{{ p.text }}</span></pre>
      <pre v-if="errorMark" class="pq__hl pq__err" aria-hidden="true">{{ errorMark.before }}<mark>{{ errorMark.at }}</mark></pre>
      <textarea
        ref="area"
        v-model="model"
        rows="1"
        spellcheck="false"
        autocomplete="off"
        :placeholder="placeholder"
        :aria-label="t('metrics.editor.aria')"
        @keydown="onKey"
        @input="sync"
        @click="sync"
        @blur="open = false"
      />
    </div>

    <ul v-if="open && suggestions.length" class="pq__suggest" role="listbox">
      <li v-for="(s, i) in suggestions" :key="s.text">
        <button
          type="button"
          role="option"
          :aria-selected="i === active"
          :class="{ 'is-active': i === active }"
          @mousedown.prevent="accept(s)"
          @mouseenter="active = i"
        >
          <code>{{ s.text }}</code>
          <span>{{ s.help ?? s.detail }}</span>
        </button>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.pq {
  position: relative;
  flex: 1;
  min-width: 0;
}

.pq__field {
  position: relative;
}

.pq__hl,
textarea {
  margin: 0;
  padding: 9px 12px;
  border: 0;
  font-family: ui-monospace, 'SF Mono', 'JetBrains Mono', Menlo, Consolas, monospace;
  font-size: 13px;
  line-height: 1.55;
  letter-spacing: 0;
  white-space: pre-wrap;
  word-break: break-all;
  tab-size: 2;
}

.pq__hl {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  color: var(--color-ink-black);
}

textarea {
  position: relative;
  display: block;
  width: 100%;
  min-height: 40px;
  resize: none;
  overflow: hidden;
  border-radius: 10px;
  outline: none;
  color: transparent;
  caret-color: var(--color-ink-black);
  background: transparent;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  transition: box-shadow 0.15s;
}

textarea:focus {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

textarea::placeholder {
  color: var(--color-smoke-gray);
}

textarea::selection {
  color: transparent;
  background: rgb(47 95 158 / 0.2);
}

.t-metric { color: var(--blue-accent); }
.t-fn { color: var(--syntax-fn); }
.t-kw { color: var(--syntax-fn); font-style: italic; }
.t-label { color: var(--green-accent); }
.t-string { color: var(--orange-accent); }
.t-number,
.t-duration { color: var(--orange-accent); }
.t-op { color: var(--color-slate-gray); }

.pq__err {
  color: transparent;
}

.pq__err mark {
  color: transparent;
  background: none;
  border-bottom: 2px solid var(--status-crit);
}

.pq__suggest {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  z-index: 30;
  width: min(560px, 100%);
  max-height: 300px;
  margin: 0;
  padding: 4px;
  overflow-y: auto;
  list-style: none;
  border-radius: 12px;
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle-2);
}

.pq__suggest button {
  display: flex;
  align-items: baseline;
  gap: 12px;
  width: 100%;
  padding: 6px 10px;
  border-radius: 8px;
  text-align: left;
}

.pq__suggest button.is-active {
  background: var(--hover-bg);
}

.pq__suggest code {
  flex: none;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
}

.pq__suggest span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}
</style>
