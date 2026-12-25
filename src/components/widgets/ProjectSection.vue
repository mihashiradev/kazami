<script setup>
import { computed, ref, watch } from 'vue'
import { CircleCheck, Server } from 'lucide-vue-next'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import UiCardGrid from '@/components/ui/UiCardGrid.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import HostTile from './HostTile.vue'
import AlertList from './AlertList.vue'
import { hostStatus, useFleetState } from '@/composables/useFleetState'
import { liveTint } from '@/lib/tint'
import { t } from '@/i18n'

const fleet = useFleetState()
const { projects } = fleet
const options = computed(() => projects.value.map((p) => ({ value: p.id, label: p.name })))
// The project could be deleted while it is on screen
const picked = ref(null)
const project = computed(() => fleet.projectById(picked.value) ?? projects.value[0] ?? null)
const projectId = computed({ get: () => project.value?.id, set: (id) => (picked.value = id) })
const hosts = computed(() => fleet.hostsOf(projectId.value))
// A large fleet is not shown whole: hosts with problems first, the rest on the project page
const HOSTS = 12
const RANK = { crit: 0, off: 0, warn: 1, ok: 2 }
const tiles = computed(() => (hosts.value.length <= HOSTS ? hosts.value : [...hosts.value].sort((a, b) => RANK[hostStatus(a)] - RANK[hostStatus(b)]).slice(0, HOSTS)))
const alerts = computed(() => fleet.alerts.value.filter((a) => a.project === projectId.value))
const online = computed(() => hosts.value.filter((r) => r.host.online).length)

// Animation direction: a project further right in the switcher makes the content move left
const dir = ref(1)
const indexOf = (id) => projects.value.findIndex((p) => p.id === id)
watch(projectId, (to, from) => (dir.value = indexOf(to) > indexOf(from) ? 1 : -1), { flush: 'sync' })

const sectionStyle = computed(() => ({ ...liveTint(project.value?.tint), '--dir': dir.value }))
</script>

<template>
  <section v-if="project" class="project tint-live" :style="sectionStyle" :aria-label="t('nav.page.project')">
    <header class="project__head">
      <div class="project__title-box">
        <Transition name="proj-slide" mode="out-in">
          <RouterLink :key="project.id" :to="`/projects/${project.id}`" class="project__title">
            <UiLetterBadge :letter="project.letter" :tint="project.tint" size="lg" />
            <h2>{{ project.name }}</h2>
          </RouterLink>
        </Transition>
      </div>
      <UiSegmented v-if="options.length > 1 && options.length <= 6" v-model="projectId" :options="options" :label="t('nav.page.project')" />
      <UiSelect v-else-if="options.length > 6" v-model="projectId" :options="options" />
    </header>

    <div class="project__grid">
      <UiCard variant="tint" class="project__hosts">
        <UiCardHeader :title="t('nav.hosts')">
          <Transition name="proj-count" mode="out-in">
            <span :key="project.id" class="tnum">{{ t('widgets.onlineOf', { n: online, total: hosts.length }) }}</span>
          </Transition>
        </UiCardHeader>
        <UiAutoHeight>
          <Transition name="proj-tiles" mode="out-in" :duration="{ enter: 640, leave: 160 }">
            <UiCardGrid :key="project.id" :count="tiles.length" :min="190" :max="2.2" :gap="8" class="project__tiles">
              <HostTile v-for="(h, i) in tiles" :key="h.id" :row="h" class="project__tile" :style="{ '--i': i }" />
            </UiCardGrid>
          </Transition>
        </UiAutoHeight>
        <UiEmpty v-if="!hosts.length" bare compact :icon="Server" :title="t('projects.overview.emptyTitle')" />
        <UiLinkMore v-if="hosts.length > tiles.length" :to="`/projects/${project.id}/hosts`" class="project__more">{{ t('widgets.moreHosts', hosts.length - tiles.length) }}</UiLinkMore>
      </UiCard>

      <UiCard variant="tint" class="project__alerts">
        <UiCardHeader :title="t('nav.page.projectAlerts')">
          <Transition name="proj-count" mode="out-in">
            <span :key="project.id" class="tnum">{{ alerts.length }}</span>
          </Transition>
        </UiCardHeader>
        <Transition v-if="alerts.length" name="proj-slide" mode="out-in">
          <AlertList :key="project.id" :alerts="alerts" fit />
        </Transition>
        <UiEmpty v-else bare compact tone="ok" :icon="CircleCheck" :text="t('widgets.alerts.empty')" />
        <UiLinkMore v-if="alerts.length" :to="`/projects/${project.id}/alerts`" class="project__more">{{ t('widgets.allAlerts') }}</UiLinkMore>
      </UiCard>
    </div>
  </section>
</template>

<style scoped>
.project {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.project__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px 16px;
  flex-wrap: wrap;
}

.project__title {
  display: flex;
  align-items: center;
  gap: 12px;
}

.project__title h2 {
  font-size: 22px;
  font-weight: 500;
  letter-spacing: -0.3px;
}

.project__grid {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
  gap: 12px;
}

.project__hosts,
.project__alerts {
  gap: 14px;
}

.project__more {
  margin-top: auto;
}

.project__title-box {
  min-width: 0;
}

/* ——— Project change ———
   The leaving content shifts against the direction, the new one arrives from the other
   side; host tiles appear one by one. --dir: 1 to the right, -1 to the left. */
.proj-slide-leave-active,
.proj-tiles-leave-active {
  transition: opacity 0.14s ease, transform 0.16s ease-in;
}

.proj-slide-leave-to,
.proj-tiles-leave-to {
  opacity: 0;
  transform: translateX(calc(var(--dir) * -16px));
}

.proj-slide-enter-active {
  transition: opacity 0.26s ease, transform 0.4s var(--ease-out);
}

.proj-slide-enter-from {
  opacity: 0;
  transform: translateX(calc(var(--dir) * 22px));
}

.proj-tiles-enter-active .project__tile {
  animation: proj-tile-in 0.42s var(--ease-out) both;
  animation-delay: calc(var(--i) * 40ms);
}

@keyframes proj-tile-in {
  from {
    opacity: 0;
    transform: translateX(calc(var(--dir) * 24px)) scale(0.98);
  }
}

.proj-count-enter-active,
.proj-count-leave-active {
  transition: opacity 0.16s ease, transform 0.2s var(--ease-out);
}

.proj-count-enter-from {
  opacity: 0;
  transform: translateY(5px);
}

.proj-count-leave-to {
  opacity: 0;
  transform: translateY(-5px);
}

@container (max-width: 820px) {
  .project__grid {
    grid-template-columns: 1fr;
  }
}
</style>
