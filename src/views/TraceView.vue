<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowDown, ArrowUpRight, SearchX, Workflow } from 'lucide-vue-next'
import { useTrace } from '@backend/traces'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import SpanDetails from '@/components/traces/SpanDetails.vue'
import TraceWaterfall from '@/components/traces/TraceWaterfall.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import { useOrganizations } from '@/composables/useOrganizations'
import { clockSec, stamp } from '@/lib/time'
import { logsOf, mainSpan, serviceColors, spanText } from '@/lib/traces'
import { t } from '@/i18n'

// One whole request: which services it went through, where it waited and where it broke, and what was logged meanwhile
const route = useRoute()
const router = useRouter()
useOrganizations().follow(route.query.org)

const { state, failed, trace, lines, reload, serviceTo } = useTrace(() => String(route.params.id).toLowerCase())
const crumbs = [{ label: t('traces.page.title'), to: '/traces' }]
const root = computed(() => trace.value?.spans[0])
const colors = computed(() => serviceColors(trace.value?.services.map((s) => s.service) ?? []))
const own = computed(() => trace.value.services.reduce((n, s) => n + s.own, 0) || 1)
const shares = computed(() => [...trace.value.services].sort((a, b) => b.own - a.own).map((s) => ({ ...s, part: (s.own / own.value) * 100 })))

// The selected step is in the URL: a link to an error can be shared. On a phone the details cover the screen and do not open by themselves
const narrow = () => window.matchMedia('(max-width: 899.98px)').matches
const span = computed(() => trace.value?.spans.find((s) => s.id === route.query.span) ?? (narrow() ? null : mainSpan(trace.value?.spans ?? [])))
const spanId = computed({ get: () => span.value?.id ?? '', set: (id) => router.replace({ query: { ...route.query, span: id || undefined } }) })

const errors = computed(() => trace.value.spans.filter((s) => s.status === 'error'))
function nextError() {
  const at = errors.value.findIndex((s) => s.id === spanId.value)
  spanId.value = errors.value[(at + 1) % errors.value.length].id
}
const text = ref('')
watch(() => route.params.id, () => (text.value = ''))

const spanOfLine = (l) => l.attrs?.find(([k]) => k === 'span_id')?.[1]
const withLogs = computed(() => new Set((lines.value ?? []).map(spanOfLine).filter(Boolean)))
const LINES = 30
const shownLines = computed(() => (lines.value ?? []).slice(0, LINES))
</script>

<template>
  <PageTopBar :title="root?.name ?? t('traces.one.title')" :crumbs="crumbs" />

  <div class="tr">
    <UiEmpty v-if="state === 'missing'" :icon="SearchX" :title="t('traces.one.missing')" :text="t('traces.one.missingText')">
      <UiButton as="RouterLink" to="/traces" variant="primary">{{ t('traces.one.all') }}</UiButton>
    </UiEmpty>
    <UiEmpty v-else-if="state === 'failed'" :icon="Workflow" :title="t('traces.one.failed')" :text="failed"><UiButton variant="ghost" @click="reload">{{ t('traces.one.again') }}</UiButton></UiEmpty>

    <template v-else-if="trace">
      <header class="tr__head">
        <div class="tr__title">
          <i :style="{ background: colors.get(root.service) }" aria-hidden="true" />
          <h1>{{ root.name }}</h1>
          <UiBadge v-if="errors.length" tone="crit">{{ t('traces.list.errors', { n: errors.length }, errors.length) }}</UiBadge>
        </div>
        <ul class="tr__facts tnum">
          <li><b>{{ spanText(trace.took) }}</b></li>
          <li>{{ root.service }}</li>
          <li>{{ stamp(trace.start, { sec: true }) }}</li>
          <li>{{ t('traces.one.services', trace.services.length) }}</li>
          <li class="tr__id"><code>{{ trace.id }}</code><UiCopyButton :text="trace.id" compact :label="t('traces.one.copy')" /></li>
        </ul>
      </header>

      <p v-for="n in trace.notes" :key="n" class="tr__note">{{ n }}</p>
      <p v-if="trace.cut" class="tr__note">{{ t('traces.one.cut', { n: trace.spans.length }) }}</p>

      <!-- Who worked how long on their own, without waiting for others -->
      <section v-if="shares.length > 1" class="tr__shares">
        <h2>{{ t('traces.one.shares') }}</h2>
        <div class="tr__bar" aria-hidden="true"><i v-for="s in shares" :key="s.service" :style="{ width: `${s.part}%`, background: colors.get(s.service) }" /></div>
        <ul class="tnum"><li v-for="s in shares" :key="s.service"><i :style="{ background: colors.get(s.service) }" aria-hidden="true" />{{ s.service }}<span>{{ spanText(s.own) }}</span></li></ul>
      </section>

      <div class="tr__body" :class="{ 'has-span': span }">
        <div class="tr__main">
          <TraceWaterfall v-model="spanId" :trace="trace" :colors="colors" :text="text">
            <div class="tr__tools">
              <UiSearchInput v-if="trace.spans.length > 5" v-model="text" size="sm" :placeholder="t('traces.one.find')" />
              <UiButton v-if="errors.length" variant="ghost" size="sm" @click="nextError"><ArrowDown />{{ t('traces.one.nextError') }}</UiButton>
            </div>
          </TraceWaterfall>

          <section class="tr__logs">
            <header><h2>{{ t('traces.one.logs') }}</h2><RouterLink v-if="shownLines.length" :to="logsOf(trace)">{{ t('traces.one.openLogs') }}<ArrowUpRight :size="13" aria-hidden="true" /></RouterLink></header>
            <ol v-if="shownLines.length">
              <li v-for="l in shownLines" :key="l.id" :class="[`is-${l.level}`, { 'is-on': span && spanOfLine(l) === span.id }]">
                <component :is="spanOfLine(l) ? 'button' : 'div'" :type="spanOfLine(l) ? 'button' : undefined" @click="spanOfLine(l) && (spanId = spanOfLine(l))"><span class="tnum">{{ clockSec(l.ts) }}</span><span>{{ l.src.name }}</span><span :title="l.msg">{{ l.msg }}</span></component>
              </li>
            </ol>
            <p v-else-if="lines">{{ t('traces.one.noLogs') }}</p>
            <p v-if="lines && lines.length > LINES"><RouterLink :to="logsOf(trace)">{{ t('traces.one.moreLogs', { n: lines.length - LINES }) }}</RouterLink></p>
          </section>
        </div>
        <SpanDetails v-if="span" class="tr__span" :trace="trace" :span="span" :color="colors.get(span.service)" :service-to="serviceTo(span)" :has-logs="withLogs.has(span.id)" @close="spanId = ''" />
      </div>
    </template>
  </div>
</template>

<style scoped>
.tr {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 48px;
}

.tr__head {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 18px;
}

.tr__title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
}

.tr__title i {
  flex: none;
  width: 11px;
  height: 11px;
  border-radius: 4px;
}

.tr__title h1 {
  min-width: 0;
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
  overflow-wrap: anywhere;
}

.tr__facts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 18px;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.tr__facts b {
  font-weight: 500;
  color: var(--color-ink-black);
}

.tr__id {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}

.tr__id code {
  overflow: hidden;
  font-size: 12px;
  text-overflow: ellipsis;
}

.tr__note {
  margin-bottom: 12px;
  padding: 10px 14px;
  border-radius: 14px;
  font-size: 13px;
  background: var(--warn-bg);
}

.tr__shares {
  display: grid;
  grid-template-columns: auto minmax(120px, 1fr) auto;
  align-items: center;
  gap: 8px 18px;
  margin-bottom: 14px;
  font-size: 12.5px;
}

.tr__shares h2 {
  font-size: 12.5px;
  font-weight: 400;
  color: var(--color-slate-gray);
}

.tr__bar {
  display: flex;
  gap: 2px;
  height: 10px;
  overflow: hidden;
  border-radius: 4px;
}

.tr__bar i {
  min-width: 2px;
}

.tr__shares ul {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.tr__shares li {
  display: flex;
  align-items: center;
  gap: 6px;
}

.tr__shares li i {
  width: 8px;
  height: 8px;
  border-radius: 3px;
}

.tr__shares li span {
  color: var(--color-slate-gray);
}

.tr__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  align-items: start;
}

.tr__body.has-span {
  grid-template-columns: minmax(0, 1fr) clamp(320px, 26cqi, 430px);
}

.tr__main {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}

.tr__span {
  position: sticky;
  top: 68px;
  max-height: calc(100vh - 84px);
}

.tr__tools {
  display: flex;
  align-items: center;
  gap: 8px;
}

.tr__tools > :first-child:not(:only-child) {
  flex: 1;
  min-width: 0;
}

.tr__logs {
  padding: 14px 18px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.tr__logs header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.tr__logs h2 {
  font-size: 14px;
  font-weight: 500;
}

.tr__logs a {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.tr__logs a:hover {
  color: var(--color-ink-black);
}

.tr__logs p {
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.tr__logs ol {
  margin: 0 -8px;
  padding: 0;
  list-style: none;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.tr__logs li > * {
  display: grid;
  grid-template-columns: max-content minmax(70px, max-content) minmax(0, 1fr);
  gap: 14px;
  width: 100%;
  padding: 5px 8px;
  border-radius: 8px;
  font: inherit;
  text-align: left;
}

.tr__logs li > button:hover,
.tr__logs li.is-on > * {
  background: rgb(var(--tone) / 0.05);
}

.tr__logs li span:nth-child(-n + 2) {
  color: var(--color-ash-gray);
}

.tr__logs li span:last-child {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tr__logs .is-error span:last-child {
  color: var(--crit-deep);
}

.tr__logs .is-warn span:last-child {
  color: var(--warn-text);
}

@media (max-width: 1023.98px) {
  .tr {
    padding: 24px 28px 48px;
  }
}

@container (max-width: 900px) {
  .tr__shares {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 899.98px) {
  .tr__body.has-span {
    grid-template-columns: minmax(0, 1fr);
  }

  .tr__span {
    position: fixed;
    inset: auto 8px 8px;
    top: auto;
    z-index: 60;
    max-height: 72vh;
  }
}

@media (max-width: 639.98px) {
  .tr {
    padding: 18px 14px 40px;
  }

  .tr__logs li > * {
    grid-template-columns: max-content minmax(0, 1fr);
  }

  .tr__logs li span:nth-child(2) {
    display: none;
  }
}
</style>
