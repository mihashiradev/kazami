<script setup>
import { computed, ref, watch } from 'vue'
import { ArrowUpRight, ChevronDown, Container, Filter, Layers, ScrollText, Server, X } from 'lucide-vue-next'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import { condition, kindLabel, logsOf, spanText, traceLink } from '@/lib/traces'
import { t } from '@/i18n'

// One step of a request: what it did, how it ended, where it ran and what the program recorded about it
const props = defineProps({
  trace: { type: Object, required: true },
  span: { type: Object, required: true },
  color: { type: String, default: '' },
  serviceTo: { type: String, default: null }, // the service page
  hasLogs: { type: Boolean, default: false }, // this step has its own lines in the logs
})
defineEmits(['close'])

const links = computed(() => {
  const { host, container } = props.span
  return [
    { icon: ScrollText, label: t(props.hasLogs ? 'traces.span.logs' : 'traces.span.traceLogs'), to: logsOf(props.trace, props.hasLogs ? props.span : null) },
    ...(props.serviceTo ? [{ icon: Layers, label: t('traces.span.service'), to: props.serviceTo }] : []),
    ...(host && container ? [{ icon: Container, label: container, to: `/hosts/${encodeURIComponent(host)}/containers/${encodeURIComponent(container)}` }] : host ? [{ icon: Server, label: host, to: `/hosts/${encodeURIComponent(host)}` }] : []),
  ]
})

// A database query and a stack text are long: they need their own card, not a table row
const LONG = ['db.query.text', 'db.statement', 'exception.stacktrace']
const isLong = ([k, v]) => LONG.includes(k) || v.length > 160 || v.includes('\n')
const attrs = computed(() => props.span.attrs.filter((x) => !isLong(x)))
const texts = computed(() => props.span.attrs.filter(isLong))
const facts = computed(() => [
  { key: t('traces.span.took'), value: spanText(props.span.took) },
  { key: t('traces.span.own'), value: spanText(props.span.own), hint: t('traces.span.ownHint') },
  { key: t('traces.span.offset'), value: `+${spanText(props.span.offset)}` },
])
const share = computed(() => Math.round((props.span.own / Math.max(1, props.trace.took)) * 100))

const program = ref(false)
watch(() => props.span.id, () => (program.value = false))
const search = (k, v) => ({ path: '/traces', query: { q: condition(k, v), all: '1' } })
</script>

<template>
  <aside class="sp" :aria-label="t('traces.span.aria')">
    <header class="sp__head">
      <i :style="{ background: color }" aria-hidden="true" />
      <span>{{ span.service }}</span>
      <UiBadge v-if="span.status === 'error'" tone="crit">{{ t('traces.facet.error') }}</UiBadge>
      <small>{{ kindLabel(span.kind) }}</small>
      <button type="button" class="sp__x" :aria-label="t('common.close')" @click="$emit('close')"><X :size="16" /></button>
    </header>
    <h2>{{ span.name }}</h2>

    <p v-if="span.message" class="sp__error">{{ span.message }}</p>
    <p v-if="span.gap" class="sp__note">{{ t('traces.span.gap') }}</p>

    <dl class="sp__nums tnum">
      <div v-for="f in facts" :key="f.key" :title="f.hint"><dt>{{ f.key }}</dt><dd>{{ f.value }}</dd></div>
    </dl>
    <p v-if="share >= 10" class="sp__share">{{ t('traces.span.share', { p: share }) }}</p>

    <nav class="sp__links">
      <RouterLink v-for="l in links" :key="l.label" :to="l.to"><component :is="l.icon" :size="13" aria-hidden="true" />{{ l.label }}</RouterLink>
    </nav>

    <section v-for="[k, v] in texts" :key="k" class="sp__text">
      <h3 class="mono">{{ k }}<UiCopyButton :text="v" compact /></h3>
      <pre>{{ v }}</pre>
    </section>

    <section v-if="span.events.length">
      <h3>{{ t('traces.span.events') }}</h3>
      <ol class="sp__events">
        <li v-for="(e, i) in span.events" :key="i" :class="{ 'is-bad': e.name === 'exception' }">
          <p><b>{{ e.name }}</b><span class="tnum">+{{ spanText(e.offset) }}</span></p>
          <template v-for="[k, v] in e.attrs" :key="k">
            <pre v-if="isLong([k, v])">{{ v }}</pre>
            <p v-else class="sp__pair"><span class="mono">{{ k }}</span><span class="mono" :title="v">{{ v }}</span></p>
          </template>
        </li>
      </ol>
    </section>

    <section v-if="attrs.length">
      <h3>{{ t('traces.span.attrs') }}</h3>
      <dl class="sp__fields">
        <div v-for="[k, v] in attrs" :key="k">
          <dt class="mono" :title="k">{{ k }}</dt>
          <dd class="mono"><span :title="v">{{ v }}</span><RouterLink :to="search(k, v)" :title="t('traces.span.find')" :aria-label="t('traces.span.findBy', { field: k })"><Filter :size="12" /></RouterLink></dd>
        </div>
      </dl>
    </section>

    <section v-if="span.links.length">
      <h3>{{ t('traces.span.links') }}</h3>
      <ul class="sp__others">
        <li v-for="l in span.links" :key="l.spanId"><RouterLink :to="traceLink(l.traceId, l.spanId)" class="mono"><ArrowUpRight :size="12" aria-hidden="true" />{{ l.traceId }}</RouterLink></li>
      </ul>
    </section>

    <section>
      <button type="button" class="sp__more" :aria-expanded="program" @click="program = !program">{{ t('traces.span.program') }}<ChevronDown :size="13" :class="{ 'is-open': program }" aria-hidden="true" /></button>
      <dl v-if="program" class="sp__fields">
        <div v-if="span.project"><dt>{{ t('traces.facet.project') }}</dt><dd><UiLetterBadge :letter="span.project.letter" :tint="span.project.tint" size="xs" />{{ span.project.name }}</dd></div>
        <div v-for="[k, v] in span.resource" :key="k"><dt class="mono" :title="k">{{ k }}</dt><dd class="mono"><span :title="v">{{ v }}</span></dd></div>
        <div v-if="span.scope"><dt>{{ t('traces.span.scope') }}</dt><dd class="mono"><span :title="span.scope">{{ span.scope }}</span></dd></div>
        <div><dt>{{ t('traces.span.id') }}</dt><dd class="mono"><span>{{ span.id }}</span><UiCopyButton :text="span.id" compact /></dd></div>
      </dl>
    </section>
    <p v-if="span.dropped" class="sp__note">{{ t('traces.span.dropped', span.dropped) }}</p>
  </aside>
</template>

<style scoped>
.sp {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
  overflow-y: auto;
  padding: 14px 16px 16px;
  border-radius: var(--radius-card);
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle);
}

.sp__head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.sp__head i {
  flex: none;
  width: 9px;
  height: 9px;
  border-radius: 3px;
}

.sp__head small {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.sp__x {
  display: none;
  place-items: center;
  width: 28px;
  height: 28px;
  margin-left: auto;
  border-radius: 8px;
}

.sp h2 {
  margin-top: -8px;
  font-size: 16px;
  font-weight: 500;
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.sp h3 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 4px;
  font-size: 11.5px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.sp__error {
  padding: 9px 12px;
  border-radius: 10px;
  font-size: 13px;
  line-height: 1.45;
  overflow-wrap: anywhere;
  color: var(--crit-deep);
  background: var(--crit-bg);
}

.sp__note,
.sp__share {
  font-size: 12px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.sp__share {
  margin-top: -8px;
}

.sp__nums {
  display: grid;
  grid-template-columns: repeat(3, auto);
  justify-content: space-between;
  gap: 12px;
  margin: 0;
}

.sp__nums dt {
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.sp__nums dd {
  margin: 1px 0 0;
  font-size: 15px;
  font-weight: 500;
}

.sp__links {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.sp__links a {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
  height: 28px;
  padding: 0 11px;
  border-radius: 9999px;
  font-size: 12.5px;
  background: var(--surface-card-mist);
  transition: background 0.15s;
}

.sp__links a:hover {
  background: var(--active-bg);
}

.sp pre {
  max-height: 260px;
  margin: 0;
  padding: 9px 12px;
  overflow: auto;
  border-radius: 10px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  background: var(--surface-card-mist);
}

.sp__fields {
  margin: 0;
  font-size: 12.5px;
}

.sp__fields div {
  display: grid;
  grid-template-columns: minmax(96px, 42%) minmax(0, 1fr);
  gap: 10px;
  align-items: center;
  min-height: 28px;
  padding: 3px 0;
  border-top: 1px solid var(--line-soft);
}

.sp__fields dt {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-ash-gray);
}

.sp__fields dd {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  margin: 0;
}

.sp__fields dd span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sp__fields dd a {
  display: grid;
  flex: none;
  place-items: center;
  width: 24px;
  height: 22px;
  margin-left: auto;
  border-radius: 6px;
  color: var(--color-ash-gray);
}

.sp__fields dd a:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.sp__events {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.sp__events li {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding-left: 10px;
  border-left: 2px solid var(--line-strong);
  font-size: 12.5px;
}

.sp__events .is-bad {
  border-left-color: var(--status-crit);
}

.sp__events p {
  display: flex;
  justify-content: space-between;
  gap: 10px;
}

.sp__events b {
  font-weight: 500;
}

.sp__events p > span:last-child {
  color: var(--color-slate-gray);
}

.sp__pair {
  flex-direction: column;
  gap: 0 !important;
}

.sp__pair span {
  overflow-wrap: anywhere;
}

.sp__pair span:first-child {
  color: var(--color-ash-gray);
}

.sp__others {
  margin: 0;
  padding: 0;
  list-style: none;
}

.sp__others a {
  display: flex;
  gap: 6px;
  align-items: center;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sp__others a:hover {
  text-decoration: underline;
}

.sp__more {
  display: flex;
  align-items: center;
  gap: 5px;
  margin-bottom: 4px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.sp__more:hover {
  color: var(--color-ink-black);
}

.sp__more svg {
  transition: transform 0.15s;
}

.sp__more .is-open {
  transform: rotate(180deg);
}

.mono {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
}

@media (max-width: 899.98px) {
  .sp__x {
    display: grid;
  }
}
</style>
