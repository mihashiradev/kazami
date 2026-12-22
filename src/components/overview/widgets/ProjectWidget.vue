<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import UiStat from '@/components/ui/UiStat.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { hostStatus, useFleetState } from '@/composables/useFleetState'
import { t } from '@/i18n'

// Health of one project: figures and the status of every host
const props = defineProps({ options: { type: Object, required: true } })
const fleet = useFleetState()
const project = computed(() => fleet.projectById(props.options.project))
const hosts = computed(() => fleet.hostsOf(props.options.project))
const online = computed(() => hosts.value.filter((r) => r.host.online).length)
const firing = computed(() => fleet.firing.value.filter((a) => a.project === props.options.project).length)
const ctr = computed(() => hosts.value.reduce((a, r) => ({ r: a.r + r.host.containers.running, t: a.t + r.host.containers.total }), { r: 0, t: 0 }))
</script>

<template>
  <UiCard v-if="project" class="pw" :aria-label="t('overview.w.project.aria', { name: project.name })">
    <RouterLink :to="`/projects/${project.id}`" class="pw__head">
      <UiLetterBadge :letter="project.letter" :tint="project.tint" size="sm" />
      <b>{{ project.name }}</b>
    </RouterLink>
    <div class="pw__stats">
      <UiStat :label="t('overview.w.project.hosts')" :value="online" :of="hosts.length" size="sm" />
      <UiStat :label="t('overview.w.project.alerts')" :value="firing" size="sm" :note="firing ? t('overview.w.project.active') : t('overview.w.project.calm')" :note-tone="firing ? 'warn' : 'muted'" />
      <UiStat :label="t('overview.w.project.containers')" :value="ctr.r" :of="ctr.t" size="sm" />
    </div>
    <div class="pw__hosts">
      <RouterLink v-for="h in hosts" :key="h.id" :to="`/hosts/${h.id}`" class="pw__host" :title="h.id">
        <UiStatusDot :status="hostStatus(h)" />{{ h.id }}
      </RouterLink>
    </div>
    <UiLinkMore :to="`/projects/${project.id}`" class="pw__more">{{ t('overview.w.project.open') }}</UiLinkMore>
  </UiCard>
  <UiCard v-else><p class="pw__gone">{{ t('overview.w.project.gone') }}</p></UiCard>
</template>

<style scoped>
.pw {
  gap: 14px;
}

.pw__head {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-size: 15px;
}

.pw__head b {
  font-weight: 500;
}

.pw__head:hover b {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.pw__stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.pw__hosts {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  font-size: 12.5px;
}

.pw__host {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--color-slate-gray);
}

.pw__host:hover {
  color: var(--color-ink-black);
}

.pw__more {
  margin-top: auto;
}

.pw__gone {
  font-size: 13.5px;
  color: var(--color-slate-gray);
}
</style>
