<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Pause, Play, Settings2 } from 'lucide-vue-next'
import { checksOn, pauseCheck, useCheckPage } from '@backend/checks'
import { Controls } from '@backend/controls'
import AsideCard from '@/components/aside/AsideCard.vue'
import FactsCard from '@/components/aside/FactsCard.vue'
import LinksCard from '@/components/aside/LinksCard.vue'
import PageSplit from '@/components/aside/PageSplit.vue'
import SelectionBar from '@/components/charts/SelectionBar.vue'
import TimelinePanel from '@/components/charts/TimelinePanel.vue'
import CheckEditor from '@/components/checks/CheckEditor.vue'
import ChecksOff from '@/components/checks/ChecksOff.vue'
import DayBars from '@/components/checks/DayBars.vue'
import IncidentList from '@/components/checks/IncidentList.vue'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { useAction } from '@/composables/useAction'
import { provideCrosshair } from '@/composables/useCrosshair'
import { provideTimeSelection } from '@/composables/useTimeSelection'
import { KINDS, certText, dayCells, everyText, expectText, percent, reasonText, uptimeOf } from '@/lib/checks'
import { agoText, duration } from '@/lib/format'
import { dayYear } from '@/lib/time'
import { t } from '@/i18n'

// Check: whether the address responds now, how fast and when it did not
const route = useRoute()
const router = useRouter()
provideCrosshair()
provideTimeSelection()
const { state, failed, check: c, reload, canChange, points, drawn, lanes, parts, closer, alerts, ruleOn, pages } = useCheckPage(() => route.params.id)
const crumbs = [{ label: t('checks.list.title'), to: '/checks' }]

const lasts = computed(() => c.value.since && duration((Date.now() - c.value.since) / 60_000))
const hint = computed(() => (['forbidden', 'no_ping'].includes(c.value.code) && c.value.stateKey === 'down' ? t(`checks.hint.${c.value.code}`) : ''))
const states = computed(() => (parts.value.some((p) => p.tone !== 'off') ? [{ id: c.value.id, name: c.value.name, label: c.value.label, parts: parts.value }] : []))
const groups = computed(() => [{ key: 'check', lanes: lanes.value }])
const incident = computed(() => (c.value.stateKey === 'down' ? { at: c.value.since, tone: 'crit' } : null))

const cells = computed(() => dayCells(c.value.days, 90, c.value.today))
// The check is a week old: "90 days" would show the same as "7"
const age = computed(() => (Date.now() - Date.parse(c.value.createdAt)) / 86_400_000)
const shares = computed(() => [7, 30, 90].filter((n, i, all) => !i || age.value > all[i - 1]).map((n) => ({ n, v: percent(uptimeOf(c.value.days, n, c.value.today)) })))
const incidents = computed(() => c.value.incidents.map((i) => ({ at: i.at, till: i.till, text: reasonText(i) })))

const facts = computed(() => {
  const x = c.value
  return [
    { key: t('checks.page.good'), value: expectText(x) },
    { key: t('checks.page.every'), value: t('checks.page.everyValue', { who: x.host || t('checks.hub'), v: everyText(x.intervalS) }), to: x.host && x.problem !== 'host_gone' ? `/hosts/${x.host}` : '' },
    { key: t('checks.page.timeout'), value: everyText(x.options.timeoutS || 10) },
    ...(x.cert ? [{ key: t('checks.page.cert'), value: t(x.cert.days < 0 ? 'checks.page.certOver' : 'checks.page.certValue', { date: dayYear(x.cert.to), days: certText(x.cert) }) }] : []),
    ...(ruleOn.value == null ? [] : [{ key: t('checks.page.alert'), value: t(ruleOn.value ? 'checks.page.alertOn' : 'checks.page.alertOff'), to: '/alerts?tab=rules' }]),
  ]
})
const shownOn = computed(() => (pages.value ?? []).map((p) => ({ id: p.id, to: p.enabled ? `/status/${p.slug}` : '/status-pages', dot: p.enabled ? 'ok' : 'off', name: p.title, note: t(p.enabled ? 'checks.pages.open' : 'checks.pages.hidden') })))

const editing = ref(false)
const { busy, error, run } = useAction()
const pause = () => run(async () => {
  await pauseCheck(c.value, c.value.stateKey !== 'paused')
  reload()
})
</script>

<template>
  <PageTopBar :title="c?.name ?? t('checks.page.fallbackTitle')" :crumbs="crumbs">
    <Controls class="hide-sm" />
  </PageTopBar>

  <div v-if="!checksOn" class="chk"><ChecksOff /></div>
  <p v-else-if="failed" class="chk-failed" role="alert">{{ failed }}</p>
  <div v-if="checksOn && state === 'missing'" class="chk chk--missing">
    <h1>{{ t('checks.page.notFound') }}</h1>
    <p>{{ t('checks.page.notFoundText') }}</p>
    <UiButton as="RouterLink" to="/checks" variant="primary">{{ t('checks.page.all') }}</UiButton>
  </div>

  <div v-else-if="checksOn && c && state === 'ready'" :key="c.id" class="chk">
    <header class="chk__head">
      <div class="chk__title">
        <UiStatusDot :status="c.dot" />
        <h1>{{ c.name }}</h1>
        <UiBadge :tone="c.tone">{{ c.label }}</UiBadge>
        <div v-if="canChange" class="chk__acts">
          <UiButton variant="ghost" size="sm" :disabled="busy" @click="pause"><component :is="c.stateKey === 'paused' ? Play : Pause" />{{ t(c.stateKey === 'paused' ? 'checks.page.resume' : 'checks.page.pause') }}</UiButton>
          <UiButton variant="ghost" size="sm" @click="editing = true"><Settings2 />{{ t('checks.pages.edit') }}</UiButton>
        </div>
      </div>
      <ul class="chk__facts">
        <li><UiLetterBadge :letter="c.project.letter" :tint="c.project.tint" size="xs" />{{ c.project.name }}</li>
        <li><component :is="KINDS[c.kind].icon" :size="14" aria-hidden="true" />{{ KINDS[c.kind].label }}</li>
        <li class="chk__target"><span>{{ c.target }}</span><UiCopyButton :text="c.target" compact :label="t('checks.page.copyTarget')" /></li>
        <li v-if="c.lastAt">{{ t('checks.page.last', { v: agoText(c.lastAt) }) }}</li>
      </ul>
    </header>
    <p v-if="error" class="chk__error" role="alert">{{ error }}</p>

    <div v-if="c.reason" class="chk__banner" :class="{ 'is-crit': c.stateKey === 'down' }">
      <p><UiStatusDot :status="c.stateKey === 'down' ? 'crit' : 'warn'" /><span><b>{{ c.reason }}</b><template v-if="lasts"> · {{ t('checks.page.since', { v: lasts }) }}</template></span></p>
      <p v-if="hint" class="chk__hint">{{ hint }}</p>
    </div>
    <div v-else-if="alerts.length" class="chk__banner" :class="{ 'is-crit': alerts.some((a) => a.severity === 'critical') }">
      <p v-for="a in alerts" :key="a.id"><UiStatusDot :status="a.severity === 'critical' ? 'crit' : 'warn'" /><RouterLink to="/alerts">{{ a.name }}</RouterLink></p>
    </div>

    <PageSplit fill>
      <TimelinePanel v-if="states.length || lanes.length" :groups="groups" :states="states" :state-title="t('checks.page.availability')" :incident="incident" :points="points">
        <template v-if="closer" #default>
          <p>{{ t('checks.page.early') }}</p>
          <UiButton variant="ghost" size="sm" @click="closer">{{ t('services.page.lastHour') }}</UiButton>
        </template>
      </TimelinePanel>
      <p v-else-if="drawn" class="chk__none">{{ t(c.stateKey === 'new' || age < 0.01 ? 'checks.page.waiting' : 'checks.page.noneYet') }}</p>

      <section class="chk__card">
        <header>
          <h2>{{ t('checks.page.daysTitle') }}</h2>
          <ul class="tnum">
            <li v-for="s in shares" :key="s.n">{{ t(`checks.page.d${s.n}`) }} <b>{{ s.v }}</b></li>
          </ul>
        </header>
        <DayBars :cells="cells" :height="36" :label="t('checks.page.daysTitle')" />
        <p class="chk__ends"><span>{{ t('checks.page.ago90') }}</span><span>{{ t('checks.page.today') }}</span></p>
        <h3>{{ t('checks.page.incidents') }}</h3>
        <IncidentList :items="incidents" :empty="t('checks.page.noIncidents')" />
      </section>

      <template #side>
        <FactsCard :facts="facts" />
        <LinksCard v-if="shownOn.length" :title="t('checks.page.pages')" :items="shownOn">
          <template #action><RouterLink to="/status-pages" class="chk__more">{{ t('checks.page.toPages') }}</RouterLink></template>
        </LinksCard>
        <AsideCard v-else-if="pages" :title="t('checks.page.pages')">
          <template #action><RouterLink to="/status-pages" class="chk__more">{{ t('checks.page.toPages') }}</RouterLink></template>
          <p class="chk__empty">{{ t('checks.page.noPages') }}</p>
        </AsideCard>
      </template>
    </PageSplit>
    <SelectionBar :points="points" />
  </div>
  <!-- Outside: after deletion the check page is gone, but the form still has to navigate to the list -->
  <CheckEditor v-model:open="editing" :check="c" @saved="reload" @removed="router.replace('/checks')" />
</template>

<style scoped>
.chk {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
}

.chk-failed,
.chk__error {
  color: var(--crit-text);
}

.chk-failed {
  padding: 20px clamp(28px, 3vw, 56px) 0;
}

.chk__error {
  margin-bottom: 12px;
  font-size: 13px;
}

.chk--missing {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  padding-top: 64px;
}

.chk--missing p {
  color: var(--color-slate-gray);
}

.chk__head {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-bottom: 18px;
}

.chk__title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
}

.chk h1 {
  min-width: 0;
  font-size: 26px;
  font-weight: 500;
  letter-spacing: -0.5px;
  overflow-wrap: anywhere;
}

.chk__acts {
  display: flex;
  gap: 8px;
  margin-left: auto;
}

.chk__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 18px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.chk__facts li {
  display: flex;
  align-items: center;
  gap: 7px;
}

.chk__target {
  min-width: 0;
  overflow-wrap: anywhere;
}

.chk__banner {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 16px;
  padding: 12px 16px;
  border-radius: 14px;
  font-size: 13.5px;
  color: var(--warn-text);
  background: color-mix(in srgb, var(--status-warn) 10%, transparent);
}

.chk__banner.is-crit {
  color: var(--crit-text);
  background: color-mix(in srgb, var(--status-crit) 8%, transparent);
}

.chk__banner p {
  display: flex;
  align-items: center;
  gap: 10px;
}

.chk__banner b {
  font-weight: 500;
}

.chk__banner .chk__hint {
  padding-left: 18px;
  font-size: 13px;
  line-height: 1.45;
}

.chk__banner a {
  text-decoration: underline;
  text-decoration-color: color-mix(in srgb, currentColor 35%, transparent);
  text-underline-offset: 3px;
}

.chk__none,
.chk__card {
  min-width: 0;
  padding: 16px 20px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.chk__none {
  padding-block: 28px;
  font-size: 13.5px;
  color: var(--color-slate-gray);
}

.chk__card {
  container-type: inline-size;
}

.chk__card header {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 6px 20px;
  margin-bottom: 14px;
}

.chk__card h2,
.chk__card h3 {
  font-size: 14px;
  font-weight: 500;
}

.chk__card h3 {
  margin: 22px 0 6px;
}

.chk__card ul {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 18px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.chk__card ul b {
  margin-left: 4px;
  font-weight: 500;
  color: var(--color-ink-black);
}

.chk__ends {
  display: flex;
  justify-content: space-between;
  margin-top: 6px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.chk__more {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.chk__more:hover {
  color: var(--color-ink-black);
}

.chk__empty {
  font-size: 13px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

@media (max-width: 1023.98px) {
  .chk {
    padding: 24px 28px 72px;
  }
}

@media (max-width: 639.98px) {
  .chk {
    padding: 18px 14px 64px;
  }

  .chk__acts {
    width: 100%;
    margin: 6px 0 0;
  }
}
</style>
