<script setup>
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiMeter from '@/components/ui/UiMeter.vue'
import { computed } from 'vue'
import { hostStatus } from '@/composables/useFleetState'
import { t } from '@/i18n'

const props = defineProps({ row: { type: Object, required: true } })
const host = computed(() => props.row.host)
const meters = [
  { key: 'cpu', label: 'CPU' },
  { key: 'mem', label: 'RAM' },
  { key: 'disk', label: t('widgets.tile.disk') },
]
</script>

<template>
  <RouterLink :to="`/hosts/${host.id}`" class="tile" :class="{ 'is-off': !host.online }">
    <div class="tile__head">
      <UiStatusDot :status="hostStatus(row)" />
      <span class="tile__name">{{ host.id }}</span>
      <span class="tile__ctr tnum" :title="t('nav.containers')">{{ host.containers.running }}/{{ host.containers.total }}</span>
    </div>
    <div class="tile__meta">{{ host.os }} · {{ host.arch }} · {{ host.cores }} vCPU</div>
    <div v-if="host.online" class="tile__meters">
      <UiMeter v-for="m in meters" :key="m.key" :label="m.label" :value="row[m.key]" />
    </div>
    <div v-else class="tile__off">{{ t('widgets.tile.agentSilent', { n: host.silentMin }) }}</div>
  </RouterLink>
</template>

<style scoped>
.tile {
  display: flex;
  flex-direction: column;
  container-type: inline-size;
  gap: 8px;
  padding: 12px 14px;
  border-radius: 12px;
  background: rgb(var(--lift) / 0.6);
  transition: background 0.15s, transform 0.2s var(--ease-out);
}

.tile:hover {
  background: var(--color-paper-white);
  transform: translateY(-1px);
}

.tile__head {
  display: flex;
  align-items: center;
  gap: 7px;
}

.tile__name {
  flex: 1;
  min-width: 0;
  font-size: 13.5px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
}

.tile__ctr {
  font-size: 12px;
  color: var(--t-mid);
}

.tile__meta {
  margin-top: -4px;
  font-size: 11.5px;
  color: var(--t-mid);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tile__meters {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

@container (min-width: 400px) {
  .tile__meters {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 18px;
  }
}

.tile.is-off .tile__name,
.tile__off {
  color: var(--t-mid);
}

.tile__off {
  font-size: 12px;
}
</style>
