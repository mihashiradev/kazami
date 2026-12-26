<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Plus } from 'lucide-vue-next'
import { Controls } from '@backend/controls'
import { useServices } from '@backend/services'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import ScopeEmpty from '@/components/layout/ScopeEmpty.vue'
import UiButton from '@/components/ui/UiButton.vue'
import ConnectModal from '@/components/services/ConnectModal.vue'
import ContainersHint from '@/components/services/ContainersHint.vue'
import ServicesPanel from '@/components/services/ServicesPanel.vue'
import { useProjectScope } from '@/composables/useProjectScope'
import { isProblem } from '@/lib/services'
import { t } from '@/i18n'

// All services: applications, databases, web servers. The state filter lives in the URL (?state=problems)
const route = useRoute()
const router = useRouter()
const { rows: every, hosts, canConnect } = useServices()
const { project, inScope } = useProjectScope()
const rows = computed(() => every.value.filter((s) => inScope(s.project.id)))

const STATES = ['all', 'problems', 'noMetrics']
const state = ref(STATES.includes(route.query.state) ? route.query.state : 'all')
watch(state, (v) => router.replace({ query: { ...route.query, state: v === 'all' ? undefined : v } }))
watch(
  () => route.query.state,
  (v) => (state.value = STATES.includes(v) ? v : 'all'),
)
const problems = computed(() => rows.value.filter(isProblem).length)
const adding = ref(false)
const canAdd = computed(() => hosts.value.some((h) => h.project.id && canConnect(h.project.id)))
</script>

<template>
  <PageTopBar :title="t('services.list.title')">
    <Controls class="hide-sm" />
    <UiButton v-if="canAdd" variant="primary" size="sm" @click="adding = true">
      <Plus />
      <span class="hide-sm">{{ t('services.list.add') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="svcs">
    <header>
      <h1>{{ t('services.list.title') }}</h1>
      <p v-if="rows.length" class="tnum">
        {{ t('services.count', rows.length) }}<template v-if="problems"> · <span class="is-crit">{{ t('hosts.needAttention', problems) }}</span></template>
      </p>
      <p>{{ t('services.list.intro') }}</p>
    </header>
    <ContainersHint :services="every" />
    <ScopeEmpty v-if="every.length && !rows.length" />
    <ServicesPanel v-else v-model:state="state" :project="project?.id">
      <template v-if="canAdd" #empty><UiButton variant="primary" @click="adding = true"><Plus />{{ t('services.list.add') }}</UiButton></template>
    </ServicesPanel>
    <ConnectModal v-model:open="adding" />
  </div>
</template>

<style scoped>
.svcs {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.svcs header {
  margin-bottom: 20px;
}

.svcs h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.svcs header p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.is-crit {
  color: var(--status-crit);
}

@media (max-width: 1023.98px) {
  .svcs {
    padding: 24px 28px 64px;
  }
}

@media (max-width: 639.98px) {
  .svcs {
    padding: 18px 14px 56px;
  }
}
</style>
