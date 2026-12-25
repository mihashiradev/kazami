<script setup>
import { computed, ref } from 'vue'
import AsideCard from '@/components/aside/AsideCard.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { bytesMb, num } from '@/lib/format'
import { t } from '@/i18n'

// Which containers use the most CPU or memory. A bar is the share of the heaviest one
const props = defineProps({ containers: { type: Array, required: true } })
const SHOW = 6
const by = ref('cpu')
const BY = [
  { value: 'cpu', label: 'CPU' },
  { value: 'mem', label: t('hosts.chart.memory') },
]
const top = computed(() => {
  const get = (c) => (by.value === 'cpu' ? c.cpuNow : c.memNow)
  const list = props.containers.filter((c) => get(c) != null).sort((a, b) => get(b) - get(a)).slice(0, SHOW)
  const most = get(list[0] ?? {}) || 1
  return list.map((c) => ({ id: c.id, name: c.name, to: `/hosts/${c.host}/containers/${c.name}`, share: get(c) / most, text: by.value === 'cpu' ? `${num(get(c), 1)} %` : bytesMb(get(c)) }))
})
</script>

<template>
  <AsideCard :title="t('hosts.host.top')">
    <template #action><UiSegmented v-model="by" :options="BY" size="sm" :label="t('hosts.host.top')" /></template>
    <ul>
      <li v-for="c in top" :key="c.id">
        <RouterLink :to="c.to">
          <span>{{ c.name }}</span>
          <b class="tnum">{{ c.text }}</b>
          <i :style="{ width: `${Math.max(1, c.share * 100)}%` }" />
        </RouterLink>
      </li>
    </ul>
  </AsideCard>
</template>

<style scoped>
ul {
  margin: 8px 0 0;
}

a {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 4px 12px;
  padding: 5px 0;
  font-size: 13px;
}

span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

a:hover span {
  text-decoration: underline;
  text-underline-offset: 3px;
}

b {
  font-weight: 500;
}

i {
  grid-column: 1 / -1;
  height: 4px;
  border-radius: 2px;
  background: var(--series-1);
  opacity: 0.75;
  transition: width 0.3s var(--ease-out);
}
</style>
