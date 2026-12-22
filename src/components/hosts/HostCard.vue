<script setup>
import { computed } from 'vue'
import { Boxes, TriangleAlert } from 'lucide-vue-next'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiMeter from '@/components/ui/UiMeter.vue'
import UiTag from '@/components/ui/UiTag.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import Sparkline from '@/components/charts/Sparkline.vue'
import { level, uptimeText } from '@/lib/hostRows'
import { num } from '@/lib/format'
import { t } from '@/i18n'

const props = defineProps({ row: { type: Object, required: true } })

const host = computed(() => props.row.host)
const loadLevel = computed(() => level('load', props.row.load, host.value))

const meters = [
  { key: 'cpu', label: 'CPU' },
  { key: 'mem', label: 'RAM', warn: 80 },
  { key: 'disk', label: t('hosts.chart.disk'), warn: 80 },
]
</script>

<template>
  <RouterLink :to="`/hosts/${host.id}`" class="host-card" :class="{ 'is-off': !host.online }">
    <header class="host-card__head">
      <UiStatusDot :status="row.status" />
      <span class="host-card__name">{{ host.id }}</span>
      <TriangleAlert v-if="row.notes.length" :size="13" class="host-card__note" :aria-label="row.notes.join('. ')" />
      <UiBadge v-if="row.alerts" tone="crit">{{ t('hosts.alerts', row.alerts) }}</UiBadge>
      <UiLetterBadge :letter="row.project.letter" :tint="row.project.tint" size="xs" :title="row.project.name" />
    </header>

    <div class="host-card__meta">{{ host.os }} · {{ host.arch }} · {{ host.cores }} vCPU · {{ t('hosts.unit.gbN', { n: host.ramGb }) }}</div>

    <template v-if="host.online">
      <div class="host-card__meters">
        <UiMeter
          v-for="m in meters"
          :key="m.key"
          :label="m.label"
          :value="row[m.key]"
          :warn="m.warn ?? 75"
        />
      </div>
      <div class="host-card__trend">
        <span>{{ t('hosts.card.cpuTrend') }}</span>
        <Sparkline :values="row.trend" :width="96" :height="22" :domain="[0, 100]" />
      </div>
    </template>
    <div v-else class="host-card__off">{{ t('hosts.card.silent', { min: host.silentMin }) }}</div>

    <footer class="host-card__foot">
      <span class="host-card__fact" :title="t('hosts.card.containersTitle')">
        <Boxes :size="13" aria-hidden="true" />
        <span class="tnum">{{ host.containers.running }}/{{ host.containers.total }}</span>
      </span>
      <span class="host-card__fact tnum" :class="loadLevel" :title="t('hosts.card.loadTitle')">
        load {{ host.online ? num(row.load, 2) : '—' }}
      </span>
      <span class="host-card__fact tnum" :title="t('hosts.card.uptimeTitle')">{{ uptimeText(host) }}</span>
    </footer>

    <div v-if="host.tags?.length" class="host-card__tags">
      <UiTag v-for="tag in host.tags" :key="tag" :tag="tag" />
    </div>
  </RouterLink>
</template>

<style scoped>
.host-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px 18px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  transition: background 0.2s, box-shadow 0.25s, transform 0.25s var(--ease-out);
}

.host-card:hover {
  background: var(--color-paper-white);
  box-shadow: var(--shadow-float);
  transform: translateY(-2px);
}

.host-card__head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.host-card__note {
  flex: none;
  color: var(--warn-mid);
}

.host-card__name {
  flex: 1;
  min-width: 0;
  font-size: 15px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.host-card__meta {
  margin-top: -6px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.host-card__meters {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.host-card__trend {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 11.5px;
  color: var(--color-ash-gray);
  --spark-color: var(--series-1);
}

.host-card__off {
  padding: 10px 12px;
  border-radius: 10px;
  font-size: 12.5px;
  color: var(--crit-text);
  background: rgb(204 74 54 / 0.08);
}

.host-card.is-off .host-card__name {
  color: var(--color-slate-gray);
}

.host-card__foot {
  display: flex;
  align-items: center;
  gap: 14px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
  font-size: 12px;
  color: var(--color-slate-gray);
}

.host-card__fact {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.host-card__fact.is-warn {
  color: var(--status-warn);
}

.host-card__fact.is-crit {
  color: var(--status-crit);
}

.host-card__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: -4px;
}
</style>
