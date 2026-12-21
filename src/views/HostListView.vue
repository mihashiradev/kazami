<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ChartLine, Plus, Trash2, TriangleAlert } from 'lucide-vue-next'
import { useAddHost, useHosts } from '@backend/hosts'
import AddHostWizard from '@/components/hosts/AddHostWizard.vue'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiTag from '@/components/ui/UiTag.vue'
import { useAction, useLoad } from '@/composables/useAction'
import { agoText, bytesText, duration } from '@/lib/format'
import { selector } from '@/lib/promql/format'
import { t } from '@/i18n'

// Hub hosts: who is connected and which agent runs there. Cards, a map and host pages will appear
// together with state history and containers
const REFRESH_MS = 15_000
const api = useHosts()
const adding = useAddHost()
const { ready, failed } = useLoad(api.load)
const timer = setInterval(() => document.hidden || api.load().catch(() => {}), REFRESH_MS)
onBeforeUnmount(() => clearInterval(timer))

const route = useRoute()
const router = useRouter()
// ?add=1: open the wizard right away (link from first setup)
const wizard = computed({
  get: () => route.query.add === '1',
  set: (on) => router.replace({ query: { ...route.query, add: on ? '1' : undefined } }),
})
const canAdd = computed(() => adding.everywhere(false) || adding.projects(false).length > 0)

const hosts = computed(() => api.hosts.value.toSorted((a, b) => a.online - b.online || a.name.localeCompare(b.name)))
const online = computed(() => hosts.value.filter((h) => h.online).length)

const confirming = ref(null)
const removing = useAction()
async function remove(h) {
  if (await removing.run(() => api.remove(h))) confirming.value = null
}

const uptime = (h) => (h.bootAt && h.online ? t('hosts.simple.uptime', { time: duration(Math.floor((Date.now() - h.bootAt) / 60000)) }) : '')
const facts = (h) => [h.os, h.arch, h.cpuCores && t('hosts.detail.cores', h.cpuCores), h.memoryBytes && bytesText(h.memoryBytes), uptime(h)].filter(Boolean).join(' · ')
const agent = (h) => [t('hosts.host.agent', { v: h.agentVersion }), h.dockerVersion && `Docker ${h.dockerVersion}`, h.ips[0]].filter(Boolean).join(' · ')
const metricsLink = (h) => ({
  path: '/metrics',
  // Over an hour: on long periods the step is coarser, and a new host would show nothing yet
  query: { p: '1h', q: ['host_cpu_usage_percent', 'host_memory_usage_percent'].map((name) => selector(name, 'host', h.name)) },
})
const problems = (h) => [
  ...(h.hostname !== h.name ? [t('hosts.simple.sameName', { name: h.hostname })] : []),
  ...(h.unknownProject ? [t('hosts.simple.unknownProject', { name: h.unknownProject })] : []),
  ...(h.insecureTls ? [t('hosts.simple.insecure')] : []),
  ...h.problems.map((p) => `${t(`hosts.problem.${p.code}`)}: ${p.detail}`),
]
</script>

<template>
  <PageTopBar :title="t('hosts.list.title')">
    <UiButton v-if="canAdd" variant="primary" size="sm" @click="wizard = true">
      <Plus />
      <span class="hide-sm">{{ t('hosts.list.add') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="hlist">
    <header>
      <h1>{{ t('hosts.list.title') }}</h1>
      <p v-if="hosts.length" class="tnum">{{ t('hosts.list.summary', { count: t('hosts.count', hosts.length), online }) }}</p>
    </header>

    <p v-if="failed" class="hlist__err" role="alert">{{ failed }}</p>
    <p v-if="removing.error.value" class="hlist__err" role="alert">{{ removing.error.value }}</p>

    <ul v-if="hosts.length" class="hlist__list">
      <li v-for="h in hosts" :key="h.id" class="hrow" :class="{ 'is-off': !h.online }">
        <UiStatusDot :status="h.online ? 'ok' : 'off'" :label="h.online ? t('hosts.simple.online') : t('hosts.map.off')" class="hrow__dot" />
        <div class="hrow__main">
          <p class="hrow__name">
            <b>{{ h.name }}</b>
            <span v-if="api.projectOf(h)" class="hrow__project">
              <UiLetterBadge :letter="api.projectOf(h).letter" :tint="api.projectOf(h).tint" size="xs" />{{ api.projectOf(h).name }}
            </span>
            <span v-else class="hrow__none">{{ t('sources.tokens.noProject') }}</span>
            <UiTag v-for="tag in h.tags" :key="tag" :tag="tag" />
          </p>
          <small>{{ facts(h) }}</small>
          <small>{{ agent(h) }}</small>
          <small v-for="p in problems(h)" :key="p" class="hrow__problem"><TriangleAlert :size="12" />{{ p }}</small>
        </div>
        <div class="hrow__state tnum">
          <span v-if="!h.online" class="hrow__silent">{{ t('hosts.simple.silent', { when: agoText(h.lastSeenAt) }) }}</span>
          <span v-if="h.dockerVersion" :title="t('hosts.card.containersTitle')">{{ t('hosts.host.containersRunning', h.containers) }}</span>
        </div>
        <div class="hrow__actions">
          <template v-if="confirming === h.id">
            <UiButton variant="ghost" size="sm" @click="confirming = null">{{ t('common.cancel') }}</UiButton>
            <UiButton variant="primary" size="sm" :disabled="removing.busy.value" @click="remove(h)">{{ t('hosts.simple.removeSure') }}</UiButton>
          </template>
          <template v-else>
            <UiButton variant="ghost" size="sm" as="RouterLink" :to="metricsLink(h)"><ChartLine />{{ t('nav.metrics') }}</UiButton>
            <UiButton v-if="api.canEdit(h)" variant="quiet" size="sm" icon-only :title="t('hosts.simple.remove')" :aria-label="t('hosts.simple.remove')" @click="confirming = h.id"><Trash2 /></UiButton>
          </template>
        </div>
        <p v-if="confirming === h.id" class="hrow__note">{{ t('hosts.simple.removeNote') }}</p>
      </li>
    </ul>

    <div v-else-if="ready" class="hlist__empty">
      <h2>{{ t('hosts.simple.emptyTitle') }}</h2>
      <p>{{ t('hosts.simple.emptyText') }}</p>
      <UiButton v-if="canAdd" variant="primary" @click="wizard = true"><Plus />{{ t('hosts.list.add') }}</UiButton>
    </div>
  </div>

  <AddHostWizard v-model:open="wizard" />
</template>

<style scoped>
.hlist {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 20px;
  padding: 32px clamp(28px, 3vw, 56px) 64px;
}

.hlist h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.hlist header p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.hlist__err {
  font-size: 13px;
  color: var(--status-crit);
}

.hlist__list {
  padding: 0;
  margin: 0;
  list-style: none;
  border: 1px solid var(--border-hairline);
  border-radius: 16px;
}

.hrow {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  gap: 4px 14px;
  align-items: start;
  padding: 16px 18px;
}

.hrow + .hrow {
  border-top: 1px solid var(--border-hairline);
}

.hrow__dot {
  margin-top: 7px;
}

.hrow__main {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.hrow__name {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 8px;
  align-items: center;
  font-size: 14px;
}

.hrow__name b {
  font-weight: 500;
  overflow-wrap: anywhere;
}

.hrow__project {
  display: inline-flex;
  gap: 6px;
  align-items: center;
  font-size: 12.5px;
}

.hrow__none {
  font-size: 12.5px;
  color: #b7791f;
}

.hrow small {
  font-size: 12.5px;
  color: var(--color-slate-gray);
  overflow-wrap: anywhere;
}

.hrow.is-off .hrow__main small {
  opacity: 0.7;
}

.hrow .hrow__problem {
  display: flex;
  gap: 6px;
  align-items: baseline;
  color: #b7791f;
}

.hrow__problem svg {
  flex: none;
  transform: translateY(1px);
}

.hrow__state {
  display: flex;
  flex-direction: column;
  gap: 3px;
  align-items: flex-end;
  padding-top: 2px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.hrow__silent {
  color: var(--status-crit);
}

.hrow__actions {
  display: flex;
  gap: 6px;
  justify-content: flex-end;
}

.hrow__note {
  grid-column: 2 / -1;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.hlist__empty {
  display: flex;
  flex-direction: column;
  gap: 10px;
  align-items: flex-start;
  max-width: 560px;
  padding: 28px 0;
}

.hlist__empty h2 {
  font-size: 16px;
  font-weight: 500;
}

.hlist__empty p {
  margin-bottom: 6px;
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

@container (max-width: 640px) {
  .hrow {
    grid-template-columns: auto minmax(0, 1fr);
  }

  .hrow__state,
  .hrow__actions,
  .hrow__note {
    grid-column: 2;
    align-items: flex-start;
    justify-content: flex-start;
  }
}

@media (max-width: 639.98px) {
  .hlist {
    padding: 18px 14px 40px;
  }
}
</style>
