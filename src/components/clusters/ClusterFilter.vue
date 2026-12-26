<script setup>
import { computed } from 'vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { t } from '@/i18n'

// Cluster filter in the host and service lists. No clusters, no list
const model = defineModel({ type: String, default: '' })
const props = defineProps({ clusters: { type: Array, required: true } })
const options = computed(() => [{ value: '', label: t('clusters.filter.all') }, ...props.clusters.map((c) => ({ value: c.id, label: c.name })), { value: 'none', label: t('clusters.filter.none') }])
</script>

<template>
  <UiSelect v-if="clusters.length" v-model="model" size="sm" :options="options" :aria-label="t('clusters.filter.label')" />
</template>
