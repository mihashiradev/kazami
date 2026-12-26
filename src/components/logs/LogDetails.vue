<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { ArrowUpRight, Filter, Sigma, TextSelect, Workflow, X } from 'lucide-vue-next'
import { useLogPatterns } from '@backend/logPatterns'
import { tracesOn } from '@backend/traces'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import PatternEditor from '@/components/logs/PatternEditor.vue'
import { TYPES } from '@/lib/logFields'
import { lineFields } from '@/lib/logPattern'
import { clockSec, stamp } from '@/lib/time'
import { TRACE_ID, traceLink } from '@/lib/traces'
import { t } from '@/i18n'

// Line details: full text, source fields and context, that is what the same
// source wrote before and after. Context matters most when analyzing a crash:
// the error is almost always explained by a couple of lines above.
const props = defineProps({
  line: { type: Object, required: true },
  context: { type: Array, default: () => [] },
  samples: { type: Array, default: () => [] }, // other lines on screen
})
const emit = defineEmits(['close', 'only-source', 'select', 'filter', 'count', 'patterns'])

const TONE = { error: 'crit', warn: 'warn', info: 'muted', debug: 'muted' }
const src = computed(() => props.line.src)

// Field patterns of this source
const { list: patterns, canEdit } = useLogPatterns()
const projectId = computed(() => src.value.projectId ?? src.value.project?.id ?? '')
const own = computed(() => patterns.value.filter((p) => p.type === src.value.type && p.name === src.value.name && (p.project ?? '') === projectId.value))
const editor = ref(false)
const samples = computed(() => [...props.context, ...props.samples.filter((l) => l.src.type === src.value.type && l.src.name === src.value.name)])

// Fields sent along with the line and those in the text itself: you can search and count by them
const MAX_FIELDS = 40
const parsed = computed(() => {
  const sent = (props.line.attrs ?? []).map(([key, value]) => ({ key, value: String(value) }))
  const found = Object.entries(lineFields(props.line.msg, own.value.map((p) => p.pattern))).map(([key, { value }]) => ({ key, value }))
  return [...sent, ...found.filter((f) => !sent.some((x) => x.key === f.key))].slice(0, MAX_FIELDS)
})

// A line knows its request, from it the whole path opens. Libraries name the field differently: trace_id, traceId
const valueOf = (name) => parsed.value.find((f) => name.test(f.key))?.value ?? ''
const trace = computed(() => {
  const id = valueOf(/^trace_?id$/i).toLowerCase()
  return tracesOn.value && TRACE_ID.test(id) ? traceLink(id, valueOf(/^span_?id$/i).toLowerCase()) : null
})

const fields = computed(() => {
  const s = src.value
  const out = [{ key: t('logs.details.type'), value: TYPES.find((tp) => tp.key === s.type)?.label }]
  if (s.host) out.push({ key: t('logs.details.host'), value: s.host, to: `/hosts/${s.host}` })
  if (s.type === 'container') {
    out.push({ key: t('logs.details.container'), value: s.name, to: s.link })
    if (s.image) out.push({ key: t('logs.details.image'), value: s.image, mono: true })
    if (s.compose) out.push({ key: 'Compose', value: s.compose })
  }
  if (s.type === 'service') {
    out.push({ key: 'service.name', value: s.name, mono: true })
    if (s.via) out.push({ key: t('logs.details.collector'), value: s.via, to: s.link })
  }
  if (s.type === 'system') out.push({ key: t('logs.details.journal'), value: 'systemd-journald' })
  return out
})

const ctxBox = ref(null)
watch(
  () => props.line.id,
  () =>
    nextTick(() => {
      // We scroll only the context list itself, not the page
      const box = ctxBox.value
      const el = box?.querySelector('.is-current')
      if (el) box.scrollTop = el.offsetTop - box.clientHeight / 2 + el.offsetHeight / 2
    }),
  { immediate: true },
)
</script>

<template>
  <aside class="log-details" :aria-label="t('logs.details.aria')">
    <header class="log-details__head">
      <UiBadge :tone="TONE[line.level]">{{ line.level }}</UiBadge>
      <span class="tnum">{{ stamp(line.ts, { sec: true }) }}</span>
      <button type="button" class="log-details__x" :aria-label="t('common.close')" @click="emit('close')"><X :size="16" /></button>
    </header>

    <div class="log-details__msg">
      <pre>{{ line.msg }}</pre>
      <UiCopyButton :text="line.msg" compact :label="t('logs.details.copyLine')" class="log-details__copy" />
    </div>

    <div class="log-details__actions">
      <button type="button" @click="emit('only-source')"><Filter :size="13" />{{ t('logs.details.onlySource') }}</button>
      <RouterLink v-if="src.link" :to="src.link"><ArrowUpRight :size="13" />{{ src.type === 'container' ? t('logs.details.container') : src.type === 'service' ? t('logs.details.source') : t('logs.details.host') }}</RouterLink>
      <RouterLink v-if="trace" :to="trace"><Workflow :size="13" />{{ t('logs.details.trace') }}</RouterLink>
      <button v-if="canEdit(projectId)" type="button" @click="editor = true"><TextSelect :size="13" />{{ t('logs.pattern.make') }}</button>
    </div>

    <dl class="log-details__fields">
      <div v-if="src.project">
        <dt>{{ t('logs.details.project') }}</dt>
        <dd><UiLetterBadge :letter="src.project.letter" :tint="src.project.tint" size="xs" />{{ src.project.name }}</dd>
      </div>
      <div v-for="f in fields" :key="f.key">
        <dt>{{ f.key }}</dt>
        <dd :class="{ mono: f.mono }">
          <RouterLink v-if="f.to" :to="f.to">{{ f.value }}</RouterLink>
          <span v-else>{{ f.value }}</span>
        </dd>
      </div>
      <div v-for="f in parsed" :key="`p-${f.key}`">
        <dt class="mono">{{ f.key }}</dt>
        <dd class="mono">
          <span :title="f.value">{{ f.value }}</span>
          <span class="log-details__do">
            <button type="button" :title="t('logs.details.filter')" :aria-label="t('logs.details.filterBy', { field: f.key })" @click="emit('filter', f.key, f.value)"><Filter :size="12" /></button>
            <button type="button" :title="t('logs.details.count')" :aria-label="t('logs.details.countBy', { field: f.key })" @click="emit('count', f.key)"><Sigma :size="12" /></button>
          </span>
        </dd>
      </div>
    </dl>

    <section class="log-details__ctx">
      <h3>{{ t('logs.details.context') }} · {{ src.host ? `${src.host} · ` : '' }}{{ src.name }}</h3>
      <ol ref="ctxBox">
        <li v-for="c in context" :key="c.id">
          <button
            type="button"
            :class="[`is-${c.level}`, { 'is-current': c.id === line.id }]"
            @click="emit('select', c)"
          >
            <span class="tnum">{{ clockSec(c.ts) }}</span>
            <span>{{ c.msg }}</span>
          </button>
        </li>
      </ol>
    </section>
    <PatternEditor v-model:open="editor" :line="line" :samples="samples" :patterns="own" @saved="emit('patterns')" />
  </aside>
</template>

<style scoped>
.log-details {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
  height: 100%;
  overflow-y: auto;
  padding: 14px 16px 16px;
  border-radius: var(--radius-card);
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle);
}

.log-details__head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.log-details__x {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  margin-left: auto;
  border-radius: 8px;
  color: var(--color-slate-gray);
}

.log-details__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.log-details__msg {
  position: relative;
  padding: 10px 34px 10px 12px;
  border-radius: 10px;
  background: var(--surface-card-mist);
}

.log-details__msg pre {
  margin: 0;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
}

.log-details__copy {
  position: absolute;
  top: 6px;
  right: 6px;
}

.log-details__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.log-details__actions > * {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 10px;
  border-radius: 9999px;
  font-size: 12.5px;
  background: var(--surface-card-mist);
  transition: background 0.15s;
}

.log-details__actions > *:hover {
  background: var(--active-bg);
}

.log-details__fields {
  margin: 0;
  font-size: 12.5px;
}

.log-details__fields div {
  display: grid;
  align-items: center;
  grid-template-columns: 96px minmax(0, 1fr);
  gap: 10px;
  padding: 5px 0;
  border-top: 1px solid var(--line-soft);
}

.log-details__fields dt {
  color: var(--color-ash-gray);
  overflow: hidden;
  text-overflow: ellipsis;
}

.log-details__fields dd {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  margin: 0;
}

.log-details__fields dd span,
.log-details__fields dd a {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.log-details__do {
  flex: none;
  display: inline-flex;
  gap: 2px;
  margin-left: auto;
}

.log-details__do button {
  display: grid;
  place-items: center;
  width: 24px;
  height: 22px;
  border-radius: 6px;
  color: var(--color-ash-gray);
}

.log-details__do button:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.log-details__fields dd a {
  text-decoration: underline;
  text-decoration-color: var(--neutral);
  text-underline-offset: 2px;
}

.mono {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
}

.log-details__ctx h3 {
  margin-bottom: 6px;
  font-size: 11.5px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.log-details__ctx ol {
  position: relative;
  max-height: 340px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
  border-radius: 10px;
  background: var(--surface-card-mist);
}

.log-details__ctx button {
  display: grid;
  grid-template-columns: 58px minmax(0, 1fr);
  gap: 8px;
  width: 100%;
  padding: 4px 10px;
  border-left: 2px solid transparent;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11px;
  line-height: 1.45;
  text-align: left;
  color: var(--color-ink-soft);
}

.log-details__ctx button span:first-child {
  color: var(--color-ash-gray);
}

.log-details__ctx button span:last-child {
  word-break: break-word;
}

.log-details__ctx button:hover {
  background: rgb(var(--lift) / 0.7);
}

.log-details__ctx .is-error span:last-child { color: var(--crit-deep); }
.log-details__ctx .is-warn span:last-child { color: var(--warn-text); }

.log-details__ctx .is-current {
  border-left-color: var(--color-ink-black);
  background: var(--color-paper-white);
}
</style>
