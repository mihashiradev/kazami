<script setup>
import { computed, ref } from 'vue'
import { ArrowRight, Plus } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import TelemetryControls from '@/components/widgets/TelemetryControls.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import MemberStack from '@/components/projects/MemberStack.vue'
import CreateProjectModal from '@/components/projects/CreateProjectModal.vue'
import { useProjects } from '@/composables/useProjects'
import { useAlerting } from '@/composables/useAlerting'
import { useSources } from '@/composables/useSources'
import { hostsOf, projectLevel, projectSummary } from '@/lib/projects'
import { isProblemHost } from '@/lib/hostRows'
import { liveTint } from '@/lib/tint'
import { t } from '@/i18n'

// All projects of the organization: the state of each in one card and a strip of hosts,
// a square per machine, so that a problem host is visible without averaging.
const pr = useProjects()
const al = useAlerting()
const src = useSources()
const createOpen = ref(false)

const RANK = { crit: 0, warn: 1, ok: 2 }

const cards = computed(() =>
  pr.projects.value
    .map((p) => {
      const s = projectSummary(p.id, { alerts: al.active.value, sources: src.sources.value })
      const strip = hostsOf(p.id)
        .map((h) => ({ id: h.id, state: !h.online ? 'off' : isProblemHost(h) ? 'warn' : 'ok' }))
        .sort((a, b) => ['off', 'warn', 'ok'].indexOf(a.state) - ['off', 'warn', 'ok'].indexOf(b.state))
      return { ...p, s, level: projectLevel(s), strip }
    })
    .sort((a, b) => b.s.hosts - a.s.hosts),
)
const totals = computed(() => ({
  hosts: cards.value.reduce((n, c) => n + c.s.hosts, 0),
  firing: cards.value.reduce((n, c) => n + c.s.firing, 0),
  attention: cards.value.filter((c) => c.level !== 'ok').length,
}))
const firstAttention = computed(() => [...cards.value].sort((a, b) => RANK[a.level] - RANK[b.level])[0])
</script>

<template>
  <PageTopBar :title="t('projects.list.title')">
    <TelemetryControls class="hide-sm" />
    <UiButton variant="primary" size="sm" @click="createOpen = true">
      <Plus />
      <span class="hide-sm">{{ t('projects.list.newProject') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="projs">
    <header class="projs__head">
      <h1>{{ t('projects.list.title') }}</h1>
      <p class="tnum">
        {{ t('projects.list.projectCount', cards.length) }} · {{ t('projects.list.hostCount', totals.hosts) }}
        <template v-if="totals.attention">
          ·
          <RouterLink :to="`/projects/${firstAttention.id}`" class="is-warn">
            {{ t('projects.list.needAttention', totals.attention) }}
          </RouterLink>
        </template>
      </p>
    </header>

    <TransitionGroup tag="div" name="proj-grid" class="projs__grid">
      <RouterLink v-for="c in cards" :key="c.id" :to="`/projects/${c.id}`" class="pcard tint-live" :style="liveTint(c.tint)">
        <div class="pcard__top">
          <UiLetterBadge :letter="c.letter" :tint="c.tint" size="lg" />
          <span class="pcard__level" :class="`is-${c.level}`">
            <UiStatusDot :status="c.level" />
            {{ t(`projects.level.${c.level}`) }}
          </span>
        </div>

        <div class="pcard__title">
          <h2>{{ c.name }}</h2>
          <p>{{ c.description || t('projects.list.noDescription') }}</p>
        </div>

        <div v-if="c.strip.length" class="pcard__strip" :aria-label="t('projects.list.stripLabel', { online: c.s.online, total: c.s.hosts })">
          <i v-for="h in c.strip" :key="h.id" :class="`is-${h.state}`" :title="h.id" />
        </div>

        <dl class="pcard__stats">
          <div>
            <dt>{{ t('projects.stat.hosts') }}</dt>
            <dd class="tnum" :class="{ 'is-crit': c.s.offline }">{{ c.s.online }}<small>/{{ c.s.hosts }}</small></dd>
          </div>
          <div>
            <dt>{{ t('projects.stat.containers') }}</dt>
            <dd class="tnum" :class="{ 'is-warn': c.s.problemContainers }" :title="c.s.problemContainers ? t('projects.list.failedContainers', { n: c.s.problemContainers }) : ''">{{ c.s.running }}<small>/{{ c.s.containers }}</small></dd>
          </div>
          <div>
            <dt>{{ t('projects.stat.alerts') }}</dt>
            <dd class="tnum" :class="{ 'is-crit': c.s.critical, 'is-warn': c.s.firing && !c.s.critical }">{{ c.s.firing || '—' }}</dd>
          </div>
          <div>
            <dt>{{ t('projects.stat.sources') }}</dt>
            <dd class="tnum">{{ c.s.sources || '—' }}</dd>
          </div>
        </dl>

        <div class="pcard__foot">
          <MemberStack :members="c.members" :max="3" />
          <span class="pcard__go">{{ t('projects.list.open') }} <ArrowRight :size="14" /></span>
        </div>
      </RouterLink>

      <button key="__new" type="button" class="pcard pcard--new" @click="createOpen = true">
        <span class="pcard__plus"><Plus :size="20" /></span>
        <b>{{ t('projects.list.newProject') }}</b>
        <small>{{ t('projects.list.newHint') }}</small>
      </button>
    </TransitionGroup>
  </div>

  <CreateProjectModal v-model:open="createOpen" />
</template>

<style scoped>
.projs {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
}

.projs__head {
  margin-bottom: 22px;
}

.projs__head h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: 36px;
  font-weight: 400;
  letter-spacing: -0.5px;
}

.projs__head p {
  margin-top: 4px;
  font-size: 14px;
  color: var(--color-slate-gray);
}

.projs__head .is-warn {
  color: #94601c;
  text-decoration: underline;
  text-decoration-color: color-mix(in srgb, currentColor 35%, transparent);
  text-underline-offset: 3px;
}

.projs__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr));
  gap: 14px;
}

/* ——— Card ——— */
.pcard {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
  padding: 20px;
  border-radius: var(--radius-elevatedcards);
  color: var(--t-ink);
  background: var(--t-bg);
  transition: box-shadow 0.25s, transform 0.25s var(--ease-out);
}

.pcard:hover {
  box-shadow: var(--shadow-float);
  transform: translateY(-2px);
}

.pcard__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.pcard__level {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 26px;
  padding: 0 11px;
  border-radius: 9999px;
  font-size: 12px;
  color: var(--color-ink-black);
  background: rgb(255 255 255 / 0.7);
}

.pcard__title h2 {
  font-family: Georgia, ui-serif, serif;
  font-size: 24px;
  font-weight: 400;
  color: var(--color-ink-black);
  overflow-wrap: anywhere;
}

.pcard__title p {
  display: -webkit-box;
  margin-top: 3px;
  overflow: hidden;
  font-size: 13px;
  line-height: 1.45;
  color: var(--t-mid);
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  min-height: calc(13px * 1.45 * 2);
}

.pcard__strip {
  display: flex;
  flex-wrap: wrap;
  gap: 3px;
}

.pcard__strip i {
  width: 12px;
  height: 12px;
  border-radius: 3px;
  background: color-mix(in srgb, var(--t-accent) 45%, transparent);
}

.pcard__strip i.is-warn {
  background: var(--status-warn);
}

.pcard__strip i.is-off {
  background: var(--status-crit);
}

.pcard__stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
  padding: 12px 14px;
  border-radius: 14px;
  background: rgb(255 255 255 / 0.6);
}

/* Narrow card: stats 2×2, otherwise the labels run together */
@container (max-width: 400px) {
  .pcard__stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    row-gap: 10px;
  }
}

.pcard__stats dt {
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.pcard__stats dd {
  margin-top: 2px;
  font-size: 17px;
  font-weight: 500;
  white-space: nowrap;
  color: var(--color-ink-black);
}

.pcard__stats dd small {
  font-size: 12px;
  font-weight: 400;
  color: var(--color-slate-gray);
}

.pcard__stats dd.is-warn {
  color: #a8691a;
}

.pcard__stats dd.is-crit {
  color: var(--status-crit);
}

.pcard__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: auto;
}

.pcard__go {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 13px;
  color: var(--t-mid);
  transition: color 0.15s, gap 0.2s var(--ease-out);
}

.pcard:hover .pcard__go {
  gap: 8px;
  color: var(--color-ink-black);
}

/* ——— New project ——— */
.pcard--new {
  align-items: flex-start;
  justify-content: center;
  gap: 8px;
  min-height: 200px;
  text-align: left;
  color: var(--color-slate-gray);
  background: transparent;
  box-shadow: inset 0 0 0 1.5px var(--border-hairline);
}

.pcard--new:hover {
  background: var(--surface-card-mist);
  box-shadow: inset 0 0 0 1.5px transparent;
}

.pcard__plus {
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  margin-bottom: 6px;
  border-radius: 12px;
  color: var(--color-ink-black);
  background: var(--surface-card-mist);
}

.pcard--new:hover .pcard__plus {
  background: var(--color-paper-white);
}

.pcard--new b {
  font-size: 15px;
  font-weight: 500;
  color: var(--color-ink-black);
}

.pcard--new small {
  max-width: 280px;
  font-size: 13px;
  line-height: 1.45;
}

.proj-grid-move {
  transition: transform 0.35s var(--ease-out);
}

.proj-grid-enter-active {
  transition: opacity 0.3s, transform 0.35s var(--ease-out);
}

.proj-grid-enter-from {
  opacity: 0;
  transform: scale(0.97);
}

@media (max-width: 1023.98px) {
  .projs {
    padding: 24px 28px 72px;
  }
}

@media (max-width: 639.98px) {
  .projs {
    padding: 18px 14px 64px;
  }

  .projs__head h1 {
    font-size: 30px;
  }

  .pcard--new {
    min-height: 0;
  }
}
</style>
