<script setup>
import { computed } from 'vue'
import HostTile from '@/components/widgets/HostTile.vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import { useFleetState } from '@/composables/useFleetState'
import { t } from '@/i18n'

// One host's card: the same tile as in the "Hosts" section, on a backing
const props = defineProps({ options: { type: Object, required: true } })
const { hostById } = useFleetState()
const row = computed(() => hostById(props.options.host))
const project = computed(() => (row.value?.project.id ? row.value.project : null))
</script>

<template>
  <UiCard class="hostw" :aria-label="t('overview.w.host.aria', { host: options.host })">
    <UiCardHeader :title="t('overview.catalog.widgets.host.name')">
      <span v-if="project" class="hostw__proj">{{ project.name }}</span>
    </UiCardHeader>
    <HostTile v-if="row" :row="row" class="hostw__tile" />
    <p v-else class="hostw__gone">{{ t('overview.w.host.gone', { host: options.host }) }}</p>
  </UiCard>
</template>

<style scoped>
.hostw {
  gap: 10px;
}

.hostw__proj {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.hostw__tile {
  flex: 1;
  background: var(--color-paper-white);
}

.hostw__gone {
  font-size: 13.5px;
  color: var(--color-slate-gray);
}
</style>
