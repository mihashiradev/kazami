<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { checksOn, useChecks } from '@backend/checks'
import CheckEditor from '@/components/checks/CheckEditor.vue'
import ChecksOff from '@/components/checks/ChecksOff.vue'
import ChecksPanel from '@/components/checks/ChecksPanel.vue'

// Project uptime checks
const props = defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})
const router = useRouter()
const { rows, canChange } = useChecks()
const mine = computed(() => rows.value.filter((c) => c.project.id === props.project.id))
const adding = ref(false)
</script>

<template>
  <ChecksOff v-if="!checksOn" />
  <ChecksPanel v-else :rows="mine" :project="project.id" :can-add="canChange(project.id)" @add="adding = true" />
  <CheckEditor v-model:open="adding" :project="project.id" @saved="router.push(`/checks/${$event}`)" />
</template>
