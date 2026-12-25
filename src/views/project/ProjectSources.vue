<script setup>
import { computed, ref } from 'vue'
import { KeyRound, Link2, Plus, Trash2, Waypoints } from 'lucide-vue-next'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiTag from '@/components/ui/UiTag.vue'
import Sparkline from '@/components/charts/Sparkline.vue'
import KindBadge from '@/components/sources/KindBadge.vue'
import BindSourceModal from '@/components/sources/BindSourceModal.vue'
import TokenModal from '@/components/sources/TokenModal.vue'
import { useSources } from '@backend/sources'
import { SOURCE_STATUS, lastSeen, rate, seriesCount, signalLabel } from '@/lib/sources'
import { normalize } from '@/lib/format'
import { useAction } from '@/composables/useAction'
import { localeTag, t } from '@/i18n'

// Project sources: who sends metrics and logs, how much, and with which keys.
const props = defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})

const src = useSources({ rates: true })
const keyList = src.keys
keyList.load().catch(() => {})
const { error, run } = useAction()
const id = computed(() => props.project.id)

// ——— Sources ———
const query = ref('')
const own = computed(() => src.sources.value.filter((s) => s.project === id.value))
const RANK = { error: 0, stale: 0, ok: 1, paused: 2, revoked: 3 }
const list = computed(() => {
  const tokens = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return own.value
    .filter((s) => {
      const hay = normalize([s.name, s.addr, s.kind, ...s.tags].join(' '))
      return tokens.every((tok) => hay.includes(tok))
    })
    .sort((a, b) => (RANK[a.status] ?? 1) - (RANK[b.status] ?? 1) || b.series - a.series)
})
const totals = computed(() => ({
  series: own.value.reduce((n, s) => n + (s.series ?? 0), 0),
  points: own.value.reduce((n, s) => n + (s.status === 'ok' ? s.pointsPerSec ?? 0 : 0), 0),
  lines: own.value.reduce((n, s) => n + (s.status === 'ok' ? s.linesPerSec ?? 0 : 0), 0),
}))
const mainRate = (s) =>
  s.pointsPerSec
    ? { v: s.pointsPerSec, unit: t('projects.sources.pointsPerSec'), key: 'points' }
    : { v: s.linesPerSec, unit: t('projects.sources.linesPerSec'), key: 'lines' }
const silent = (s) => s.status === 'stale' || s.status === 'paused' || s.status === 'revoked'

// ——— Unknown: waiting to be linked, may turn out to be ours ———
const unbound = computed(() => src.sources.value.filter((s) => s.status === 'unknown'))
const bindOpen = ref(false)
const bindSource = ref(null)
function bind(s) {
  bindSource.value = s
  bindOpen.value = true
}

// ——— Project ingest keys ———
const tokenOpen = ref(false)
const confirmToken = ref(null)
const keys = computed(() => keyList.keys.value.filter((tk) => tk.project === id.value))
const usage = (tid) => src.tokenUsage.value[tid] ?? []
const usedText = (tk) => {
  if (tk.revoked) return t('projects.sources.keyRevoked')
  if (usage(tk.id).some((s) => s.status !== 'stale')) return t('projects.sources.keyInUse')
  if (tk.lastUsedAt == null) return t('projects.sources.keyNeverUsed')
  const min = Math.round((Date.now() - tk.lastUsedAt) / 60000)
  if (min < 60) return t('format.minAgo', { n: min })
  if (min < 1440) return t('format.hAgo', { n: Math.round(min / 60) })
  return t('format.dAgo', { n: Math.round(min / 1440) })
}
const date = (iso) => new Date(iso).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric' })
</script>

<template>
  <div class="ptab">
    <section class="ptab__section psrc__first">
      <header class="ptab__section-head">
        <h2>{{ t('projects.stat.sources') }}</h2>
        <p v-if="own.length" class="tnum">
          {{ seriesCount(totals.series) }}
          <template v-if="totals.points"> · {{ rate(totals.points) }} {{ t('projects.sources.pointsPerSec') }}</template>
          <template v-if="totals.lines"> · {{ rate(totals.lines) }} {{ t('projects.sources.linesPerSec') }}</template>
        </p>
        <UiLinkMore v-if="own.length && src.canEdit({ project: project.id })" to="/settings/sources?add=1">{{ t('projects.sources.connect') }}</UiLinkMore>
      </header>

      <template v-if="own.length">
        <UiSearchInput v-if="own.length > 4" v-model="query" :placeholder="t('projects.sources.searchPlaceholder')" class="ptab__search" />
        <ul class="ptab__list">
          <li v-for="s in list" :key="s.id">
            <RouterLink :to="`/settings/sources/${s.id}`" class="srcrow" :class="`is-${s.status}`">
              <span class="srcrow__name">
                <UiStatusDot :status="SOURCE_STATUS[s.status].dot" />
                <span>
                  <b>{{ s.name }}</b>
                  <small class="tnum">{{ s.addr }} · {{ s.signals.map(signalLabel).join(', ') }}</small>
                </span>
              </span>
              <KindBadge :kind="s.kind" :transport="s.transport" class="srcrow__kind" />
              <span class="srcrow__tags">
                <UiTag v-for="tag in s.tags.slice(0, 3)" :key="tag" :tag="tag" />
              </span>
              <span class="srcrow__rate">
                <Sparkline :values="src.rates.value[s.id][mainRate(s).key]" :width="64" :height="20" />
                <span class="tnum">{{ silent(s) ? '—' : rate(mainRate(s).v) }} <small>{{ mainRate(s).unit }}</small></span>
              </span>
              <span class="srcrow__seen">
                <UiBadge v-if="s.status !== 'ok'" :tone="SOURCE_STATUS[s.status].tone">{{ SOURCE_STATUS[s.status].label }}</UiBadge>
                <small v-else>{{ lastSeen(s) }}</small>
              </span>
            </RouterLink>
          </li>
          <li v-if="!list.length" class="psrc__none">{{ t('projects.sources.noMatch') }}</li>
        </ul>
      </template>
      <UiEmpty v-else :icon="Waypoints" :title="t('sources.list.noneTitle')" :text="t('projects.sources.empty')">
        <UiButton v-if="src.canEdit({ project: project.id })" as="RouterLink" to="/settings/sources?add=1" variant="primary"><Plus />{{ t('projects.sources.connect') }}</UiButton>
      </UiEmpty>
    </section>

    <p v-if="error" class="psrc__err" role="alert">{{ error }}</p>

    <section v-if="unbound.length && src.canOrg.value" class="ptab__section psrc__unbound">
      <header class="ptab__section-head">
        <h2>{{ t('projects.sources.unboundTitle') }}</h2>
        <p>{{ t('projects.sources.unboundHint') }}</p>
      </header>
      <ul class="ptab__list">
        <li v-for="s in unbound" :key="s.id" class="unb">
          <RouterLink :to="`/settings/sources/${s.id}`" class="unb__name">
            <b>{{ s.name }}</b>
            <small class="tnum">{{ s.addr }} · {{ seriesCount(s.series) }}</small>
          </RouterLink>
          <KindBadge :kind="s.kind" />
          <span class="srcrow__tags"><UiTag v-for="tag in s.tags.slice(0, 3)" :key="tag" :tag="tag" /></span>
          <UiButton v-if="src.canOrg.value" variant="ghost" size="sm" @click="bind(s)"><Link2 />{{ t('projects.sources.bind') }}</UiButton>
        </li>
      </ul>
    </section>

    <section class="ptab__section">
      <header class="ptab__section-head">
        <h2>{{ t('projects.sources.keysTitle') }}</h2>
        <p>{{ t('projects.sources.keysHint') }}</p>
        <UiButton v-if="keyList.projects.value.some((p) => p.id === project.id)" variant="ghost" size="sm" @click="tokenOpen = true"><Plus />{{ t('projects.sources.newKey') }}</UiButton>
      </header>
      <ul v-if="keys.length" class="ptab__list">
        <li v-for="tk in keys" :key="tk.id" class="tok" :class="{ 'is-revoked': tk.revoked }">
          <KeyRound :size="16" class="tok__icon" />
          <div class="tok__main">
            <b>{{ tk.name }}</b>
            <small class="tnum"><code>{{ tk.prefix }}…</code> · {{ t('projects.sources.keyCreated', { date: date(tk.createdAt) }) }} · {{ usedText(tk) }}</small>
          </div>
          <span class="tok__users">
            <RouterLink v-for="s in usage(tk.id)" :key="s.id" :to="`/settings/sources/${s.id}`" class="k-chip">{{ s.name }}</RouterLink>
          </span>
          <span class="tok__actions">
            <template v-if="!tk.revoked">
              <UiButton v-if="confirmToken !== tk.id" variant="quiet" size="sm" @click="confirmToken = tk.id">{{ t('projects.sources.revoke') }}</UiButton>
              <UiButton v-else variant="primary" size="sm" @click="run(async () => (await keyList.revoke(tk), (confirmToken = null)))">
                {{ usage(tk.id).length ? t('projects.sources.revokeUsed', usage(tk.id).length) : t('projects.sources.revoke') }}
              </UiButton>
            </template>
            <UiButton v-else variant="quiet" size="sm" icon-only :title="t('common.delete')" @click="run(() => keyList.remove(tk))"><Trash2 /></UiButton>
          </span>
        </li>
      </ul>
      <UiEmpty v-else compact :icon="KeyRound" :title="t('sources.tokens.emptyTitle')" :text="t('projects.sources.noKeys')" />
    </section>
  </div>

  <BindSourceModal v-model:open="bindOpen" :source="bindSource" />
  <TokenModal v-model:open="tokenOpen" :project="project.id" :api="keyList" />
</template>

<style scoped src="./tab.css"></style>
<style scoped>
.psrc__err {
  font-size: 12.5px;
  color: var(--status-crit);
}

.psrc__first {
  margin-top: 0;
}

.psrc__none {
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.psrc__none {
  padding: 18px 16px;
}

code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

/* ——— Source ——— */
.srcrow {
  display: grid;
  grid-template-columns: minmax(200px, 2fr) 150px minmax(0, 1.2fr) 170px 120px;
  gap: 14px;
  align-items: center;
  min-height: 58px;
  padding: 0 16px;
  font-size: 13px;
  transition: background 0.15s;
}

.srcrow:hover {
  background: var(--hover-bg);
}

.srcrow.is-paused,
.srcrow.is-revoked {
  color: var(--color-slate-gray);
}

.srcrow__name {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.srcrow__name > span:last-child,
.unb__name {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.srcrow__name b,
.unb__name b {
  overflow: hidden;
  font-weight: 500;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.srcrow__name small,
.unb__name small {
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.srcrow__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  min-width: 0;
}

.srcrow__rate {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
}

.srcrow__rate small,
.srcrow__seen small {
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.srcrow__seen {
  display: flex;
  justify-content: flex-end;
}

/* ——— Unknown ——— */
.psrc__unbound .ptab__list {
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--status-warn) 40%, transparent);
  background: color-mix(in srgb, var(--status-warn) 5%, transparent);
}

.unb {
  display: grid;
  grid-template-columns: minmax(180px, 1.6fr) auto minmax(0, 1.4fr) auto;
  gap: 14px;
  align-items: center;
  padding: 12px 12px 12px 16px;
  font-size: 13px;
}

/* ——— Keys ——— */
.tok {
  display: grid;
  grid-template-columns: auto minmax(200px, 1.4fr) minmax(0, 1.4fr) auto;
  gap: 14px;
  align-items: center;
  padding: 14px 16px;
}

.tok.is-revoked .tok__main,
.tok.is-revoked .tok__users {
  opacity: 0.5;
}

.tok__icon {
  color: var(--color-slate-gray);
}

.tok__main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.tok__main b {
  font-size: 13.5px;
  font-weight: 500;
}

.tok__main small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.tok__users {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

@container (max-width: 1000px) {
  .srcrow {
    grid-template-columns: minmax(180px, 2fr) 140px 160px 110px;
  }

  .srcrow__tags {
    display: none;
  }

  .unb {
    grid-template-columns: minmax(0, 1fr) auto auto;
  }

  .unb .srcrow__tags {
    display: none;
  }

  .tok {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .tok__users {
    display: none;
  }
}

@container (max-width: 640px) {
  .srcrow {
    grid-template-columns: minmax(0, 1fr) auto;
    padding: 10px 14px;
  }

  .srcrow__kind,
  .srcrow__rate {
    display: none;
  }

  .unb {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .unb > :nth-child(2) {
    display: none;
  }
}
</style>
