<script setup>
import { computed } from 'vue'
import AsideCard from '@/components/aside/AsideCard.vue'
import EventsCard from '@/components/aside/EventsCard.vue'
import FactsCard from '@/components/aside/FactsCard.vue'
import LinksCard from '@/components/aside/LinksCard.vue'
import { bytesMb, duration } from '@/lib/format'
import { typeLabel } from '@/lib/services'
import { t } from '@/i18n'

// Next to the charts: what happened, what the service consists of (slot), how it is run and who lives in the same stack
const props = defineProps({
  service: { type: Object, required: true },
  events: { type: Array, required: true },
  neighbours: { type: Array, required: true },
})

const facts = computed(() => {
  const s = props.service
  const list = s.containers
  const uniq = (get) => [...new Set(list.map(get).filter(Boolean))]
  const out = []
  if (list.length) {
    const ports = [...new Set(list.flatMap((c) => c.ports))]
    const started = list.filter((c) => c.startedMin != null && c.stateKey !== 'silent').map((c) => c.startedMin)
    const [now] = s.stateKey === 'down' ? [] : started.sort((a, b) => a - b)
    out.push({ key: t('containers.page.image'), value: uniq((c) => c.image).join(', '), mono: true, copy: true })
    if (now != null) out.push({ key: t('containers.page.started'), value: t('containers.ago', { v: duration(now) }) })
    out.push(
      { key: t('services.page.memLimit'), value: uniq((c) => c.memLimitMb && bytesMb(c.memLimitMb)).join(', ') || t('services.page.noLimit') },
      { key: t('containers.page.ports'), value: ports.join(', ') || t('containers.page.notPublished'), mono: ports.length > 0 },
      { key: t('containers.page.network'), value: uniq((c) => c.network).join(', '), mono: true },
      { key: 'Restart policy', value: s.swarm ? 'Swarm' : uniq((c) => c.restartPolicy).join(', '), mono: !s.swarm },
    )
  } else {
    out.push({ key: t('services.page.program'), value: typeLabel(s) }, { key: t('services.page.version'), value: s.versions.join(', ') || '—', mono: true })
    if (s.instances?.length) out.push({ key: t('services.page.instanceNames'), value: s.instances.map((i) => i.name).join(', '), mono: true })
  }
  // Main numbers that have no chart of their own
  const drawn = new Set(s.charts.map((c) => c.of))
  for (const m of s.main) if (!drawn.has(m.key)) out.push({ key: m.label, value: [m.value, m.unit].filter(Boolean).join(' ') })
  return out
})
const near = computed(() => props.neighbours.map((n) => ({ id: n.id, to: `/services/${n.id}`, dot: n.dot, name: n.name, note: n.hosts.length ? n.hosts.join(', ') : n.cluster ? t('clusters.service.noContainers') : 'OTLP' })))
</script>

<template>
  <EventsCard :events="events" :empty="t('services.page.noEvents')" />
  <AsideCard class="sa__links"><slot /></AsideCard>
  <FactsCard :facts="facts" />
  <LinksCard v-if="near.length" :title="t('services.page.sameStack', { name: service.stack })" :items="near" />
</template>

<style scoped>
.sa__links {
  padding: 14px 8px 10px;
}
</style>
