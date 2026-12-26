<script setup>
import { computed, ref } from 'vue'
import { onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { Plus } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import MemberStack from '@/components/projects/MemberStack.vue'
import { checksOn } from '@backend/checks'
import { useFleet } from '@backend/fleet'
import { pages } from '@backend/pages'
import { projectTools as tools, useProjectSummary } from '@backend/projectSummary'
import { useProjects } from '@backend/projects'
import { liveTint } from '@/lib/tint'
import { t } from '@/i18n'

// Project: header in the project color, summary and inner sections (nested routes).
// Tabs only for the sections the data source has.
const route = useRoute()
const router = useRouter()
const pr = useProjects()
const { ready } = pr
const { canAddTo } = useFleet()
const summaryOf = useProjectSummary()

const project = computed(() => pr.byId(route.params.id))
const summary = computed(() => (project.value ? summaryOf(project.value.id) : null))

const TABS = ['overview', 'hosts', 'services', 'containers', 'checks', 'alerts', 'sources', 'settings']
// Sources open from project settings and do not take a separate tab
const tab = computed(() => (route.meta.tab === 'sources' ? 'settings' : (route.meta.tab ?? 'overview')))
const page = (v) => pages[`project${v[0].toUpperCase()}${v.slice(1)}`]
const tabs = computed(() => {
  const s = summary.value ?? {}
  return [
    { value: 'overview', label: t('projects.page.tabOverview') },
    { value: 'hosts', label: `${t('projects.stat.hosts')} · ${s.hosts ?? '…'}` },
    { value: 'services', label: t('nav.services') },
    { value: 'containers', label: `${t('projects.stat.containers')} · ${s.containers ?? '…'}` },
    ...(checksOn.value ? [{ value: 'checks', label: t('nav.checks') }] : []),
    { value: 'alerts', label: s.firing ? `${t('projects.stat.alerts')} · ${s.firing}` : t('projects.stat.alerts') },
    { value: 'settings', label: t('common.settings') },
  ].filter((o) => page(o.value))
})
function openTab(v) {
  router.push(`/projects/${route.params.id}${v === 'overview' ? '' : `/${v}`}`)
}

// Direction of the transition between sections: further right, the content slides out to the left
const dir = ref(1)
onBeforeRouteUpdate((to, from) => {
  if (to.meta.tab && from.meta.tab) dir.value = TABS.indexOf(to.meta.tab) >= TABS.indexOf(from.meta.tab) ? 1 : -1
})

const facts = computed(() => {
  const s = summary.value
  if (!s) return []
  return [
    {
      key: 'hosts',
      to: 'hosts',
      text: s.hosts ? t('projects.page.hostsOnline', { online: s.online, total: s.hosts }, s.hosts) : t('projects.page.noHosts'),
      tone: s.offline ? 'crit' : '',
    },
    {
      key: 'ctr',
      to: 'containers',
      text: s.problemContainers
        ? t('projects.page.containersFailed', s.problemContainers)
        : s.containers
          ? t('projects.page.containersRunning', s.running)
          : t('projects.page.noContainers'),
      tone: s.problemContainers ? 'warn' : '',
    },
    ...(s.firing == null ? [] : [{
      key: 'alerts',
      to: 'alerts',
      text: s.firing ? t('projects.page.alertsFiring', s.firing) : t('projects.page.noAlerts'),
      tone: s.critical ? 'crit' : s.firing ? 'warn' : '',
    }]),
    ...(s.staleSources ? [{ key: 'src', to: 'sources', text: `${t('projects.stat.sources')}: ${t('projects.overview.sourcesStale', { n: s.staleSources })}`, tone: 'warn' }] : []),
  ]
})

const wizardOpen = ref(false)
const crumbs = [{ label: t('projects.list.title'), to: '/projects' }]
</script>

<template>
  <PageTopBar :title="project?.name ?? t('projects.page.fallbackTitle')" :crumbs="crumbs">
    <component :is="tools.telemetry" v-if="tools.telemetry" class="hide-sm" />
    <UiButton v-if="project && canAddTo(project.id)" variant="primary" size="sm" @click="wizardOpen = true">
      <Plus />
      <span class="hide-sm">{{ t('projects.page.addHost') }}</span>
    </UiButton>
  </PageTopBar>

  <div v-if="!project && ready" class="proj-page proj-page--missing">
    <h1>{{ t('projects.page.notFound') }}</h1>
    <p>{{ t('projects.page.notFoundText', { id: route.params.id }) }}</p>
    <UiButton as="RouterLink" to="/projects" variant="primary">{{ t('projects.page.allProjects') }}</UiButton>
  </div>

  <div v-else-if="project" class="proj-page">
    <header class="proj-head tint-live" :style="liveTint(project.tint)">
      <div class="proj-head__main">
        <UiLetterBadge :letter="project.letter" :tint="project.tint" size="lg" />
        <div class="proj-head__text">
          <h1>{{ project.name }}</h1>
          <p v-if="project.description">{{ project.description }}</p>
        </div>
      </div>

      <div class="proj-head__side">
        <span v-if="summary" class="proj-head__level" :class="`is-${summary.level}`">
          <UiStatusDot :status="summary.level" />
          {{ t(`projects.level.${summary.level}`) }}
        </span>
        <MemberStack :members="project.members" :to="`/projects/${project.id}/settings#members`" />
      </div>

      <ul v-if="facts.length" class="proj-head__facts">
        <li v-for="f in facts" :key="f.key">
          <RouterLink :to="`/projects/${project.id}/${f.to}`" :class="f.tone && `is-${f.tone}`">{{ f.text }}</RouterLink>
        </li>
      </ul>
    </header>

    <nav v-if="tabs.length > 1" class="proj-tabs" :aria-label="t('projects.page.sections')">
      <UiSegmented :model-value="tab" :options="tabs" :label="t('projects.page.sections')" @update:model-value="openTab" />
    </nav>

    <RouterView v-slot="{ Component, route: r }">
      <Transition :name="dir > 0 ? 'proj-fwd' : 'proj-back'" mode="out-in">
        <component :is="Component" :key="r.meta.tab" :project="project" :summary="summary" @add-host="wizardOpen = true" />
      </Transition>
    </RouterView>
  </div>

  <component :is="tools.addHost" v-if="project && tools.addHost" v-model:open="wizardOpen" :project="project.id" />
</template>

<style scoped>
.proj-page {
  container-type: inline-size;
  padding: 28px clamp(28px, 3vw, 56px) 96px;
}

.proj-page--missing {
  max-width: 560px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  padding-top: 64px;
}

.proj-page--missing h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: 36px;
  font-weight: 400;
}

.proj-page--missing p {
  margin-bottom: 12px;
  color: var(--color-slate-gray);
}

/* ——— Header ——— */
.proj-head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 14px 24px;
  padding: 22px 24px 20px;
  border-radius: var(--radius-elevatedcards);
  color: var(--t-ink);
  background: var(--t-bg);
}

.proj-head__main {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  min-width: 0;
}

.proj-head__main :deep(.ui-badge) {
  margin-top: 4px;
}

.proj-head__text {
  min-width: 0;
}

.proj-head__text h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: 32px;
  font-weight: 400;
  letter-spacing: -0.5px;
  line-height: 1.15;
  color: var(--color-ink-black);
  overflow-wrap: anywhere;
}

.proj-head__text p {
  max-width: 640px;
  margin-top: 4px;
  font-size: 14px;
  line-height: 1.5;
  color: var(--t-mid);
}

.proj-head__side {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 10px;
}

.proj-head__level {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 28px;
  padding: 0 12px;
  border-radius: 9999px;
  font-size: 12.5px;
  color: var(--color-ink-black);
  background: rgb(var(--lift) / 0.7);
}

.proj-head__facts {
  grid-column: 1 / -1;
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.proj-head__facts a {
  display: block;
  padding: 4px 11px;
  border-radius: 9999px;
  font-size: 12.5px;
  color: var(--t-ink);
  background: rgb(var(--lift) / 0.55);
  transition: background 0.15s;
}

.proj-head__facts a:hover {
  background: rgb(var(--lift) / 0.9);
}

.proj-head__facts a.is-warn {
  color: var(--warn-text);
}

.proj-head__facts a.is-crit {
  color: var(--crit-text);
}

/* ——— Sections ——— */
.proj-tabs {
  position: sticky;
  top: 56px;
  z-index: 5;
  margin: 0 -8px 6px;
  padding: 14px 8px 10px;
  background: linear-gradient(var(--color-paper-white) 78%, transparent);
}

.proj-fwd-enter-active,
.proj-back-enter-active {
  transition: opacity 0.22s ease, transform 0.3s var(--ease-out);
}

.proj-fwd-leave-active,
.proj-back-leave-active {
  transition: opacity 0.12s ease, transform 0.12s ease;
}

.proj-fwd-enter-from,
.proj-back-leave-to {
  opacity: 0;
  transform: translateX(18px);
}

.proj-fwd-leave-to,
.proj-back-enter-from {
  opacity: 0;
  transform: translateX(-18px);
}

@container (max-width: 640px) {
  .proj-head {
    grid-template-columns: minmax(0, 1fr);
    padding: 18px;
  }

  .proj-head__side {
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
  }

  .proj-head__text h1 {
    font-size: 26px;
  }
}

@media (max-width: 1023.98px) {
  .proj-page {
    padding: 22px 28px 72px;
  }
}

@media (max-width: 639.98px) {
  .proj-page {
    padding: 16px 14px 64px;
  }
}
</style>
