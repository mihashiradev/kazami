<script setup>
import ServicesPanel from '@/components/services/ServicesPanel.vue'

// Project services
defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})
</script>

<template>
  <ServicesPanel :project="project.id" />
</template>
