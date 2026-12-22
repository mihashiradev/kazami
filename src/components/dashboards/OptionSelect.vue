<script setup>
import { computed } from 'vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useWidgetOptions } from '@backend/dashboards'

// A list of hosts, projects, containers or services; before is what goes in front of them
const model = defineModel({ type: String, default: '' })
const props = defineProps({
  kind: { type: String, required: true },
  before: { type: Array, default: () => [] },
  size: { type: String, default: 'md' },
})
const options = useWidgetOptions([props.kind])
const list = computed(() => {
  const all = [...props.before, ...options[props.kind].value]
  return all.some((o) => o.value === model.value) ? all : [...all, { value: model.value, label: model.value }]
})
</script>

<template>
  <UiSelect v-model="model" :options="list" :size="size" />
</template>
