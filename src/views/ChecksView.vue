<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Plus } from 'lucide-vue-next'
import { checksOn, useChecks } from '@backend/checks'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import ScopeEmpty from '@/components/layout/ScopeEmpty.vue'
import UiButton from '@/components/ui/UiButton.vue'
import CheckEditor from '@/components/checks/CheckEditor.vue'
import ChecksOff from '@/components/checks/ChecksOff.vue'
import ChecksPanel from '@/components/checks/ChecksPanel.vue'
import { useProjectScope } from '@/composables/useProjectScope'
import { t } from '@/i18n'

// Uptime checks. The state filter lives in the URL (?state=problems)
const route = useRoute()
const router = useRouter()
const { rows: every, canAdd } = useChecks()
const { project, inScope } = useProjectScope()
const rows = computed(() => every.value.filter((c) => inScope(c.project.id)))

const STATES = ['all', 'problems', 'cert']
const state = ref('all')
watch(state, (v) => router.replace({ query: { ...route.query, state: v === 'all' ? undefined : v } }))
watch(
  () => route.query.state,
  (v) => (state.value = STATES.includes(v) ? v : 'all'),
  { immediate: true },
)
const down = computed(() => rows.value.filter((c) => c.stateKey === 'down').length)
const adding = ref(false)
</script>

<template>
  <PageTopBar :title="t('checks.list.title')">
    <UiButton v-if="checksOn && canAdd && every.length" variant="primary" size="sm" :aria-label="t('checks.list.add')" @click="adding = true">
      <Plus />
      <span class="hide-sm">{{ t('checks.list.add') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="chks">
    <header>
      <h1>{{ t('checks.list.title') }}</h1>
      <p v-if="checksOn && rows.length" class="tnum">
        {{ t('checks.pages.checksN', rows.length) }}<template v-if="down"> · <span class="is-crit">{{ t('checks.list.downN', { n: down }) }}</span></template>
      </p>
      <p>{{ t('checks.list.intro') }}</p>
    </header>
    <ChecksOff v-if="!checksOn" />
    <ScopeEmpty v-else-if="every.length && !rows.length" />
    <ChecksPanel v-else v-model:state="state" :rows="rows" :can-add="canAdd" @add="adding = true" />
    <CheckEditor v-model:open="adding" :project="project?.id" @saved="router.push(`/checks/${$event}`)" />
  </div>
</template>

<style scoped>
.chks {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.chks header {
  margin-bottom: 20px;
}

.chks h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.chks header p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.is-crit {
  color: var(--crit-text);
}

@media (max-width: 1023.98px) {
  .chks {
    padding: 24px 28px 64px;
  }
}

@media (max-width: 639.98px) {
  .chks {
    padding: 18px 14px 56px;
  }
}
</style>
