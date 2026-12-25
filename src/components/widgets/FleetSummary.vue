<script setup>
import UiCard from '@/components/ui/UiCard.vue'
import UiStat from '@/components/ui/UiStat.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { computed } from 'vue'
import { useHubState } from '@backend/overview'
import { useSources } from '@backend/sources'
import { useFleetState } from '@/composables/useFleetState'
import { t } from '@/i18n'

const { rows, online, containers } = useFleetState()
const src = useSources()
const hub = useHubState()
const offline = computed(() => rows.value.length - online.value.length)
const stopped = computed(() => containers.value.total - containers.value.running)
const items = computed(() => [
  { label: t('nav.hosts'), value: online.value.length, of: rows.value.length, note: t('widgets.summary.offline', { n: offline.value }), tone: offline.value ? 'warn' : 'muted', to: '/hosts' },
  { label: t('nav.containers'), value: containers.value.running, of: containers.value.total, note: t('widgets.summary.stopped', { n: stopped.value }), tone: stopped.value ? 'warn' : 'muted', to: '/containers' },
  // Sources are set up once: the tile appears only when some source has no project chosen
  ...(src.counts.value.unknown
    ? [{ label: t('nav.sources'), value: src.counts.value.all, note: t('widgets.summary.unassigned', { n: src.counts.value.unknown }), tone: 'warn', to: '/settings/sources' }]
    : []),
  { label: t('widgets.summary.hub'), value: hub.value.healthy ? t('widgets.summary.hubOk') : t('widgets.summary.hubDown'), note: hub.value.note, to: hub.value.healthy ? '/settings' : '/alerts', hub: true },
])
</script>

<template>
  <UiCard variant="float" pad="sm" class="summary" :aria-label="t('widgets.summary.label')">
    <RouterLink v-for="it in items" :key="it.label" :to="it.to" class="summary__item">
      <UiStat :value="it.value" :of="it.of ?? null" :note="it.note" :note-tone="it.tone">
        <template #label>
          <UiStatusDot v-if="it.hub" :status="hub.healthy ? 'ok' : 'crit'" />
          {{ it.label }}
        </template>
      </UiStat>
    </RouterLink>
  </UiCard>
</template>

<style scoped>
.summary {
  container-type: inline-size;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(0, 1fr));
  padding: 8px;
}

.summary__item {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: center;
  padding: 14px 16px;
  border-radius: 14px;
  transition: background 0.15s;
}

.summary__item:hover {
  background: var(--color-fog-white);
}

.summary__item + .summary__item::before {
  content: '';
  position: absolute;
  left: 0;
  top: 18px;
  bottom: 18px;
  width: 1px;
  background: var(--border-hairline);
}

@container (max-width: 560px) {
  .summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .summary__item::before {
    display: none;
  }
  .summary__item {
    padding: 12px;
  }
}
</style>
