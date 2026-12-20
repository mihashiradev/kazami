<script setup>
import UiCard from '@/components/ui/UiCard.vue'
import UiStat from '@/components/ui/UiStat.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { computed } from 'vue'
import { HUB } from '@/data/mock'
import { useSources } from '@/composables/useSources'
import { fleet } from '@/lib/fleet'
import { num } from '@/lib/format'
import { t } from '@/i18n'

const offline = fleet.hosts.length - fleet.online.length
const stopped = fleet.containers.total - fleet.containers.running

const src = useSources()
const items = computed(() => [
  { label: t('nav.hosts'), value: fleet.online.length, of: fleet.hosts.length, note: t('widgets.summary.offline', { n: offline }), tone: offline ? 'warn' : 'muted', to: '/hosts' },
  { label: t('nav.containers'), value: fleet.containers.running, of: fleet.containers.total, note: t('widgets.summary.stopped', { n: stopped }), tone: stopped ? 'warn' : 'muted', to: '/containers' },
  {
    label: t('nav.sources'),
    value: src.counts.value.all,
    note: src.counts.value.unknown ? t('widgets.summary.unassigned', { n: src.counts.value.unknown }) : 'OTLP, Prometheus, syslog',
    tone: src.counts.value.unknown ? 'warn' : 'muted',
    to: '/sources',
  },
  { label: t('widgets.summary.hub'), value: HUB.healthy ? t('widgets.summary.hubOk') : t('widgets.summary.hubDown'), note: `${HUB.version} · TSDB ${t('format.gb', { n: num(HUB.tsdbGb, 1) })}`, to: '/settings', hub: true },
])
</script>

<template>
  <UiCard variant="float" pad="sm" class="summary" :aria-label="t('widgets.summary.label')">
    <RouterLink v-for="it in items" :key="it.label" :to="it.to" class="summary__item">
      <UiStat :value="it.value" :of="it.of ?? null" :note="it.note" :note-tone="it.tone">
        <template #label>
          <UiStatusDot v-if="it.hub" :status="HUB.healthy ? 'ok' : 'crit'" />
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
  grid-template-columns: repeat(4, minmax(0, 1fr));
  padding: 8px;
}

.summary__item {
  position: relative;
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
