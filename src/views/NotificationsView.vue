<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowDown, ArrowUp, BellRing, CornerDownRight, Pencil, Plus, Send, Trash2 } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiAddTile from '@/components/ui/UiAddTile.vue'
import UiCardGrid from '@/components/ui/UiCardGrid.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import ChannelBadge from '@/components/notifications/ChannelBadge.vue'
import ChannelEditor from '@/components/notifications/ChannelEditor.vue'
import RouteEditor from '@/components/notifications/RouteEditor.vue'
import MatchersEditor from '@/components/alerts/MatchersEditor.vue'
import AlertLabels from '@/components/alerts/AlertLabels.vue'
import { useAlerting, useDeliveries, useRouting } from '@backend/alerting'
import { useAction } from '@/composables/useAction'
import { channelType } from '@/lib/channels'
import { matcherText, spanLabel } from '@/lib/alerting'
import { clock, dayShort, stamp } from '@/lib/time'
import { t } from '@/i18n'

// Notifications: delivery channels, routes from an alert to a channel and the delivery log.
const route = useRoute()
const router = useRouter()
const al = useAlerting()
const { busy, error, run } = useAction()
al.loadHints()

const TABS = ['channels', 'routes', 'log']
const tab = computed({
  get: () => (TABS.includes(route.query.tab) ? route.query.tab : 'channels'),
  set: (v) => router.replace({ query: { tab: v === 'channels' ? undefined : v } }),
})
const failing = computed(() => al.state.channels.filter((c) => c.enabled && al.channelStatus.value[c.id]?.last?.status === 'error'))
const tabs = computed(() => [
  { value: 'channels', label: t('notifications.view.tabs.channels', { n: al.state.channels.length }) },
  { value: 'routes', label: t('notifications.view.tabs.routes', { n: al.state.routes.length + 1 }) },
  { value: 'log', label: t('notifications.view.tabs.log') },
])

// ——— Channels ———
const channelOpen = ref(false)
const channelEditing = ref(null)
function editChannel(c = null) {
  channelEditing.value = c
  channelOpen.value = true
}
// Old /notifications/:id links lead here with ?channel=
watch(
  () => [route.query.channel, al.notifyReady.value],
  ([id]) => {
    const c = id && al.state.channels.find((x) => x.id === id)
    if (c && !channelOpen.value) editChannel(c)
  },
  { immediate: true },
)
watch(channelOpen, (v) => {
  if (!v && route.query.channel) router.replace({ query: { ...route.query, channel: undefined } })
})
const usedIn = (id) => [...al.state.routes, al.state.defaultRoute].filter((r) => r.channels.includes(id))
/** Enabled channels that no route leads to: nothing will arrive there */
const lonely = computed(() => al.state.channels.filter((c) => c.enabled && !usedIn(c.id).length))
const testResult = ref({})
async function quickTest(c) {
  testResult.value[c.id] = { pending: true }
  testResult.value[c.id] = await al.testChannel(c).catch((e) => ({ status: 'error', error: e.text ?? String(e) }))
}

// ——— Routes ———
const routeOpen = ref(false)
const routeEditing = ref(null)
function editRoute(r = null) {
  routeEditing.value = r
  routeOpen.value = true
}
const confirmDelete = ref(null)
const channelsOf = (ids) => ids.map((id) => al.state.channels.find((c) => c.id === id)).filter(Boolean)

// Test: which routes and channels will get an alert with these labels
const sim = ref([
  { label: 'severity', op: '=', value: 'critical' },
])
const simLabels = computed(() => Object.fromEntries(sim.value.filter((m) => m.label.trim()).map((m) => [m.label.trim(), m.value])))
const simResult = useRouting(() => simLabels.value)
const simHit = (r) => simResult.value.routes.includes(r.id)

// ——— Log ———
const logChannel = ref('all')
const logStatus = ref('all')
const DELIVERY = {
  ok: ['ok', t('notifications.delivery.ok')],
  error: ['crit', t('notifications.delivery.error')],
  silenced: ['muted', t('notifications.delivery.silenced')],
  skipped: ['muted', t('notifications.delivery.skipped')],
  queued: ['warn', t('notifications.delivery.queued')],
}
const KIND = { fired: t('notifications.kind.fired'), repeated: t('notifications.kind.repeated'), resolved: t('notifications.kind.resolved'), test: t('notifications.kind.test') }
const all = (v) => (v === 'all' ? undefined : v)
const log = useDeliveries(() => (tab.value === 'log' ? { channel: all(logChannel.value), status: all(logStatus.value) } : null))
const logDays = computed(() => {
  const days = []
  for (const d of log.items.value) {
    const day = dayShort(d.ts)
    if (days.at(-1)?.day !== day) days.push({ day, items: [] })
    days.at(-1).items.push(d)
  }
  return days
})
// Filters are needed when there is something to choose from
const logUsed = computed(() => log.items.value.length > 0 || logChannel.value !== 'all' || logStatus.value !== 'all')
const logChannelOptions = computed(() => [{ value: 'all', label: t('notifications.view.allChannels') }, ...al.state.channels.map((c) => ({ value: c.id, label: c.name }))])
const simRoutes = computed(() =>
  simResult.value.routes.map((id) => (id === 'default' ? t('notifications.view.simDefault') : t('notifications.view.simNum', { n: al.state.routes.findIndex((r) => r.id === id) + 1 }))).join(' → '),
)
const stats = computed(() => {
  const s = { ok: 0, error: 0, silenced: 0 }
  for (const c of Object.values(al.channelStatus.value)) (s.ok += c.sent), (s.error += c.failed), (s.silenced += c.silenced)
  return s
})
</script>

<template>
  <PageTopBar :title="t('notifications.title')">
    <template v-if="!al.canNotify.value" />
    <UiButton v-else-if="tab === 'routes'" variant="primary" size="sm" @click="editRoute()">
      <Plus />
      <span class="hide-sm">{{ t('notifications.view.newRoute') }}</span>
    </UiButton>
    <UiButton v-else variant="primary" size="sm" @click="editChannel()">
      <Plus />
      <span class="hide-sm">{{ t('notifications.view.newChannel') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="notif">
    <header class="notif__head">
      <h1>{{ t('notifications.title') }}</h1>
      <p class="tnum">
        {{ t('notifications.view.lead') }} ·
        {{ t('notifications.view.stats', { ok: stats.ok, error: stats.error }) }}
      </p>
    </header>

    <div v-if="failing.length" class="notif__warn">
      <UiStatusDot status="crit" />
      <p>
        <b>{{ failing.map((c) => c.name).join(', ') }}</b> —
        {{ t('notifications.view.lastFailed', { error: al.channelStatus.value[failing[0].id].last.error }) }}
      </p>
      <UiButton variant="ghost" size="sm" @click="editChannel(failing[0])">{{ t('notifications.view.check') }}</UiButton>
    </div>

    <div class="notif__toolbar">
      <UiSegmented v-model="tab" :options="tabs" size="sm" :label="t('notifications.view.tabs.label')" />
    </div>

    <p v-if="error || al.failed.value" class="notif__err" role="alert">{{ error || al.failed.value }}</p>
    <p v-if="!al.canNotify.value" class="notif__muted notif__note">{{ t('notifications.view.readOnly') }}</p>
    <p v-else-if="tab !== 'log' && lonely.length" class="notif__muted notif__note">{{ t('notifications.view.unused', { list: lonely.map((c) => c.name).join(', ') }) }}</p>

    <!-- Channels -->
    <UiCardGrid v-if="tab === 'channels' && al.state.channels.length" :count="al.state.channels.length" :min="300">
      <article v-for="c in al.state.channels" :key="c.id" class="ccard" :class="{ 'is-off': !c.enabled }">
        <header class="ccard__head" @click="al.canNotify.value && editChannel(c)">
          <i :style="{ background: channelType(c.type).color }"><component :is="channelType(c.type).icon" :size="18" /></i>
          <div>
            <h2>{{ c.name }}</h2>
            <p>{{ channelType(c.type).label }} · {{ channelType(c.type).target(c.config) }}</p>
          </div>
          <button type="button" class="k-switch" :aria-pressed="c.enabled" :disabled="busy || !al.canNotify.value" :title="c.enabled ? t('alerts.view.turnOff') : t('alerts.view.turnOn')" @click.stop="run(() => al.toggleChannel(c))"><i /></button>
        </header>

        <div class="ccard__status">
          <template v-if="!c.enabled"><UiStatusDot status="off" />{{ t('notifications.view.off') }}</template>
          <template v-else-if="al.channelStatus.value[c.id]?.last?.status === 'error'">
            <UiStatusDot status="crit" /><span class="is-err">{{ al.channelStatus.value[c.id].last.error }}</span>
          </template>
          <template v-else-if="al.channelStatus.value[c.id]?.last">
            <UiStatusDot status="ok" />{{ t('notifications.view.lastSent', { time: stamp(al.channelStatus.value[c.id].last.ts) }) }}
          </template>
          <template v-else><UiStatusDot status="ok" />{{ t('notifications.view.ready') }}</template>
        </div>

        <dl class="ccard__stats">
          <div>
            <dt>{{ t('notifications.view.sent') }}</dt>
            <dd class="tnum">{{ al.channelStatus.value[c.id]?.sent ?? 0 }}</dd>
          </div>
          <div>
            <dt>{{ t('notifications.view.failed') }}</dt>
            <dd class="tnum" :class="{ 'is-err': al.channelStatus.value[c.id]?.failed }">{{ al.channelStatus.value[c.id]?.failed ?? 0 }}</dd>
          </div>
          <div>
            <dt>{{ t('notifications.view.routes') }}</dt>
            <dd class="tnum">{{ usedIn(c.id).length }}</dd>
          </div>
        </dl>

        <footer v-if="al.canNotify.value" class="ccard__foot">
          <UiButton variant="ghost" size="sm" :disabled="!c.enabled || testResult[c.id]?.pending" @click="quickTest(c)"><Send />{{ t('notifications.view.test') }}</UiButton>
          <UiButton variant="quiet" size="sm" @click="editChannel(c)"><Pencil />{{ t('notifications.view.configure') }}</UiButton>
          <span v-if="testResult[c.id] && !testResult[c.id].pending" class="ccard__test" :title="testResult[c.id].error" :class="testResult[c.id].status === 'ok' ? 'is-ok' : 'is-err'">
            {{ testResult[c.id].status === 'ok' ? t('notifications.view.delivered') : t('notifications.view.error') }}
          </span>
        </footer>
      </article>

      <template v-if="al.canNotify.value" #tail><UiAddTile :title="t('notifications.view.addChannel')" :text="t('notifications.view.addChannelTypes')" @add="editChannel()" /></template>
    </UiCardGrid>
    <UiEmpty v-else-if="tab === 'channels'" :icon="BellRing" :title="t('notifications.view.channelsEmptyTitle')" :text="t('notifications.view.channelsEmptyText')">
      <UiButton v-if="al.canNotify.value" variant="primary" @click="editChannel()"><Plus />{{ t('notifications.view.addChannel') }}</UiButton>
    </UiEmpty>

    <!-- Routes -->
    <section v-else-if="tab === 'routes'" class="routes">
      <div class="routes__main">
        <ol class="rtlist">
          <li v-for="(r, i) in al.state.routes" :key="r.id" class="rt" :class="{ 'is-hit': simHit(r), 'is-off': r.enabled === false }">
            <span class="rt__num tnum">{{ i + 1 }}</span>
            <div class="rt__main" @click="al.canNotify.value && editRoute(r)">
              <strong>{{ r.name }}</strong>
              <div class="rt__matchers">
                <span v-for="m in r.matchers" :key="m.label + m.value" class="k-chip">{{ matcherText(m) }}</span>
                <span v-if="!r.matchers.length" class="k-chip">{{ t('notifications.view.anyAlert') }}</span>
              </div>
              <div class="rt__to">
                <span class="rt__arrow">→</span>
                <ChannelBadge v-for="c in channelsOf(r.channels)" :key="c.id" :channel="c" />
              </div>
              <small class="tnum">
                {{ t('notifications.view.routeMeta', { keys: r.groupBy.join(', ') || '—', wait: spanLabel(r.wait), repeat: spanLabel(r.repeat) }) }}
                <template v-if="r.continue"> · <CornerDownRight :size="12" /> {{ t('notifications.view.continues') }}</template>
              </small>
            </div>
            <div v-if="al.canNotify.value" class="rt__actions">
              <UiButton variant="quiet" size="sm" icon-only :title="t('notifications.view.up')" :disabled="busy || i === 0" @click="run(() => al.moveRoute(r.id, -1))"><ArrowUp /></UiButton>
              <UiButton variant="quiet" size="sm" icon-only :title="t('notifications.view.down')" :disabled="busy || i === al.state.routes.length - 1" @click="run(() => al.moveRoute(r.id, 1))"><ArrowDown /></UiButton>
              <UiButton v-if="confirmDelete !== r.id" variant="quiet" size="sm" icon-only :title="t('common.delete')" @click="confirmDelete = r.id"><Trash2 /></UiButton>
              <UiButton v-else variant="primary" size="sm" :disabled="busy" @click="run(() => al.removeRoute(r.id))">{{ t('alerts.view.confirmDelete') }}</UiButton>
            </div>
          </li>
          <li class="rt is-default" :class="{ 'is-hit': simHit(al.state.defaultRoute) }">
            <span class="rt__num">∗</span>
            <div class="rt__main" @click="al.canNotify.value && editRoute(al.state.defaultRoute)">
              <strong>{{ t('notifications.view.default') }}</strong>
              <div class="rt__matchers"><span class="k-chip">{{ t('notifications.view.defaultMatch') }}</span></div>
              <div class="rt__to">
                <span class="rt__arrow">→</span>
                <ChannelBadge v-for="c in channelsOf(al.state.defaultRoute.channels)" :key="c.id" :channel="c" />
                <em v-if="!al.state.defaultRoute.channels.length">{{ t('notifications.view.nowhere') }}</em>
              </div>
              <small class="tnum">{{ t('notifications.view.defaultMeta', { wait: spanLabel(al.state.defaultRoute.wait), repeat: spanLabel(al.state.defaultRoute.repeat) }) }}</small>
            </div>
          </li>
        </ol>
        <UiAddTile v-if="al.canNotify.value" class="routes__tile" :title="t('notifications.route.add')" :text="t('notifications.view.routeHint')" @add="editRoute()" />
      </div>

      <aside class="sim">
        <h3>{{ t('notifications.view.simTitle') }}</h3>
        <p>{{ t('notifications.view.simHint') }}</p>
        <MatchersEditor v-model="sim" :value-hints="al.valueHints.value" :empty-text="t('notifications.view.simEmpty')" />
        <div class="sim__result">
          <span>{{ t('notifications.view.simRecipients') }}</span>
          <div>
            <ChannelBadge v-for="c in channelsOf(simResult.channels)" :key="c.id" :channel="c" />
            <em v-if="!simResult.channels.length">{{ t('notifications.view.nobody') }}</em>
          </div>
          <small>
            {{ t('notifications.view.simVia', { n: simResult.routes.length, list: simRoutes }, simResult.routes.length) }}
          </small>
        </div>
      </aside>
    </section>

    <!-- Log -->
    <section v-else>
      <div v-if="logUsed" class="log__filters">
        <UiSelect v-model="logChannel" :options="logChannelOptions" size="sm" />
        <UiSegmented
          v-model="logStatus"
          :options="[
            { value: 'all', label: t('common.all') },
            { value: 'ok', label: t('notifications.view.logOk', { n: stats.ok }) },
            { value: 'error', label: t('notifications.view.logError', { n: stats.error }) },
            { value: 'silenced', label: t('notifications.view.logSilenced', { n: stats.silenced }) },
          ]"
          size="sm"
          :label="t('notifications.view.statusLabel')"
        />
      </div>
      <div v-for="d in logDays" :key="d.day" class="log__day">
        <h3>{{ d.day }}</h3>
        <ul>
          <li v-for="x in d.items" :key="x.id + x.ts" class="lrow">
            <time class="tnum">{{ clock(x.ts) }}</time>
            <ChannelBadge :channel="x.channel" class="lrow__ch" />
            <span class="lrow__what">
              <span class="lrow__kind" :class="`is-${x.kind}`">{{ KIND[x.kind] }}</span>
              <strong>{{ x.title }}</strong>
              <span v-if="x.more" class="k-chip">{{ t('notifications.view.andMore', { n: x.more }) }}</span>
              <AlertLabels :labels="x.labels" :limit="2" />
            </span>
            <span class="lrow__status">
              <UiBadge :tone="DELIVERY[x.status][0]">{{ DELIVERY[x.status][1] }}</UiBadge>
              <small v-if="x.error" class="is-err">{{ x.error }}</small>
              <small v-else-if="x.status === 'ok'" class="tnum">{{ t('notifications.view.ms', { n: x.latencyMs }) }}</small>
            </span>
          </li>
        </ul>
      </div>
      <p v-if="log.failed.value" class="notif__err" role="alert">{{ log.failed.value }}</p>
      <UiNothing v-else-if="logUsed && !logDays.length && log.ready.value" :text="t('notifications.view.logEmpty')" @reset="((logChannel = 'all'), (logStatus = 'all'))" />
      <UiEmpty v-else-if="!logDays.length && log.ready.value" :icon="Send" :title="t('notifications.view.logNoneTitle')" :text="t('notifications.view.logNoneText')" />
      <UiButton v-if="log.next.value" variant="ghost" class="routes__add" :disabled="log.busy.value" @click="log.more()">{{ t('alerts.history.more') }}</UiButton>
    </section>
  </div>

  <ChannelEditor v-model:open="channelOpen" :channel="channelEditing" />
  <RouteEditor v-model:open="routeOpen" :route="routeEditing" />
</template>

<style scoped>
.notif {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.notif__head h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.notif__head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.notif__warn {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 18px;
  padding: 12px 14px 12px 16px;
  border-radius: 14px;
  font-size: 13px;
  background: color-mix(in srgb, var(--status-crit) 8%, transparent);
}

.notif__warn p {
  flex: 1;
}

.notif__warn b {
  font-weight: 500;
}

.notif__toolbar {
  margin: 20px 0 14px;
}

.notif__muted {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.notif__err {
  margin-bottom: 10px;
  font-size: 12.5px;
  color: var(--status-crit);
}

.notif__note {
  margin-bottom: 12px;
}

.is-err {
  color: var(--status-crit);
}

.is-ok {
  color: var(--status-ok);
}

/* ——— Channels ——— */
.ccard {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px;
  border-radius: 18px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.ccard.is-off .ccard__head > i,
.ccard.is-off .ccard__stats {
  opacity: 0.45;
}

.ccard__head {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: 12px;
  align-items: center;
  cursor: pointer;
}

.ccard__head > i {
  display: grid;
  place-items: center;
  width: 38px;
  height: 38px;
  border-radius: 11px;
  color: #fff;
}

.ccard__head h2 {
  overflow: hidden;
  font-size: 14.5px;
  font-weight: 500;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.ccard__head p {
  overflow: hidden;
  margin-top: 2px;
  font-size: 12.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.ccard__status {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 20px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.ccard__stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
  margin: 0;
  padding: 12px 0 0;
  border-top: 1px solid var(--border-hairline);
}

.ccard__stats dt {
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.ccard__stats dd {
  margin: 2px 0 0;
  font-size: 18px;
  font-weight: 500;
}

.ccard__foot {
  display: flex;
  align-items: center;
  gap: 4px;
}

.ccard__test {
  margin-left: auto;
  font-size: 12.5px;
}

/* ——— Routes ——— */
.routes {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 340px;
  gap: 12px;
}

.routes__main {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}

/* The list is shorter than the test on the right: a tile reaches down to its bottom */
.routes__tile {
  flex: 1 0 auto;
  min-height: 92px;
}

.rtlist {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.rt {
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr) auto;
  gap: 12px;
  padding: 14px 14px 14px 12px;
  border-radius: 16px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  transition: box-shadow 0.2s, background 0.2s;
}

.rt.is-hit {
  background: color-mix(in srgb, var(--status-ok) 6%, transparent);
  box-shadow: inset 0 0 0 1.5px var(--status-ok);
}

.rt.is-default {
  background: var(--color-fog-white);
}

.rt.is-default.is-hit {
  background: color-mix(in srgb, var(--status-ok) 6%, var(--color-fog-white));
}

.rt__num {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

.rt__main {
  display: flex;
  flex-direction: column;
  gap: 7px;
  min-width: 0;
  cursor: pointer;
}

.rt__main strong {
  font-size: 14px;
  font-weight: 500;
}

.rt__matchers,
.rt__to {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
}

.rt__matchers {
  gap: 4px;
}

.rt__arrow {
  color: var(--color-ash-gray);
}

.rt__main small {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.rt__actions {
  display: flex;
  align-items: flex-start;
  gap: 2px;
}

.routes__add {
  margin-top: 12px;
}

.sim {
  position: sticky;
  top: 72px;
  align-self: start;
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 18px;
  border-radius: 18px;
  background: var(--color-fog-white);
  --surface-card-mist: var(--color-paper-white);
}

.sim h3 {
  font-size: 14px;
  font-weight: 500;
}

.sim > p {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.sim__result {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 12px;
  border-top: 1px solid var(--border-hairline);
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.sim__result div {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
  color: var(--color-ink-black);
}

.sim__result small {
  font-size: 12px;
}

/* ——— Log ——— */
.log__filters {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 14px;
}

.log__day + .log__day {
  margin-top: 20px;
}

.log__day h3 {
  margin-bottom: 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.log__day ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.lrow {
  display: grid;
  grid-template-columns: 44px 190px minmax(0, 1fr) auto;
  gap: 14px;
  align-items: center;
  padding: 8px 0;
  font-size: 13px;
}

.lrow + .lrow {
  border-top: 1px solid var(--border-hairline);
}

.lrow time {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.lrow__what {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  min-width: 0;
}

.lrow__what strong {
  font-weight: 500;
}

.lrow__kind {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.lrow__kind.is-fired {
  color: var(--status-crit);
}

.lrow__kind.is-resolved {
  color: var(--status-ok);
}

.lrow__status {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
}

.lrow__status small {
  max-width: 220px;
  overflow: hidden;
  font-size: 11.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-ash-gray);
}

.lrow__status small.is-err {
  color: var(--status-crit);
}

@container (max-width: 860px) {
  .routes {
    grid-template-columns: minmax(0, 1fr);
  }

  .sim {
    position: static;
  }

  .lrow {
    grid-template-columns: 44px minmax(0, 1fr) auto;
  }

  .lrow__ch {
    display: none;
  }
}
</style>
