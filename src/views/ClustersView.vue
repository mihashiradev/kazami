<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Boxes, Plus } from 'lucide-vue-next'
import { clustersOn, useClusters } from '@backend/clusters'
import ClustersOff from '@/components/clusters/ClustersOff.vue'
import ConnectCluster from '@/components/clusters/ConnectCluster.vue'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import ScopeEmpty from '@/components/layout/ScopeEmpty.vue'
import UiAddTile from '@/components/ui/UiAddTile.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCardGrid from '@/components/ui/UiCardGrid.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { useProjectScope } from '@/composables/useProjectScope'
import { CLUSTER_KIND, say, sortClusters } from '@/lib/clusters'
import { t } from '@/i18n'

// List of clusters. If there is only one cluster, open it right away: a one-row list says nothing
const route = useRoute()
const router = useRouter()
const { rows: every, ready, failed, canAdd, lost } = useClusters()
const { inScope } = useProjectScope()
const rows = computed(() => sortClusters(every.value.filter((c) => inScope(c.project?.id))))

const adding = ref(route.query.add === '1')
watch(adding, (v) => !v && route.query.add && router.replace({ query: {} }))
watch(
  () => clustersOn.value && ready.value && !adding.value && !route.query.list && every.value.length === 1 && every.value[0].id,
  (id) => id && router.replace(`/clusters/${id}`),
  { immediate: true },
)
</script>

<template>
  <PageTopBar :title="t('nav.clusters')">
    <UiButton v-if="clustersOn && canAdd && every.length" variant="primary" size="sm" :aria-label="t('clusters.connect.action')" @click="adding = true"><Plus /><span class="hide-sm">{{ t('clusters.connect.action') }}</span></UiButton>
  </PageTopBar>

  <div class="cls">
    <header>
      <h1>{{ t('nav.clusters') }}</h1>
      <p v-if="clustersOn && rows.length" class="tnum">{{ t('clusters.count', rows.length) }}</p>
    </header>
    <ClustersOff v-if="!clustersOn" />
    <template v-else>
      <p v-if="failed" class="cls__failed" role="alert">{{ failed }}</p>
      <!-- Worker servers of the cluster know nothing about it: only a manager can tell -->
      <p v-if="lost.length" class="cls__lost">{{ t('clusters.list.lost', { hosts: lost.join(', ') }, lost.length) }}</p>
      <ScopeEmpty v-if="every.length && !rows.length" />
      <UiCardGrid v-else-if="rows.length" :count="rows.length" :min="320">
        <RouterLink v-for="c in rows" :key="c.id" :to="`/clusters/${c.id}`" class="clc">
          <header><UiStatusDot :status="c.dot" /><h2>{{ c.name }}</h2><UiBadge :tone="c.tone">{{ c.label }}</UiBadge></header>
          <p>{{ c.phrase }}</p>
          <footer class="tnum"><span>{{ CLUSTER_KIND[c.kind] }} {{ c.version }}</span><span>{{ say(c.kind, 'nodes', c.nodes.length) }} · {{ t('clusters.services', c.services.length) }}</span></footer>
        </RouterLink>
        <template v-if="canAdd" #tail><UiAddTile :title="t('clusters.connect.action')" :text="t('clusters.connect.tile')" @add="adding = true" /></template>
      </UiCardGrid>
      <UiEmpty v-else-if="ready" :icon="Boxes" :title="t('clusters.list.none')" :text="t('clusters.list.noneText')">
        <UiButton v-if="canAdd" variant="primary" @click="adding = true"><Plus />{{ t('clusters.connect.action') }}</UiButton>
      </UiEmpty>
    </template>
  </div>
  <ConnectCluster v-if="clustersOn" v-model:open="adding" />
</template>

<style scoped>
.cls {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.cls > header {
  margin-bottom: 20px;
}

.cls h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.cls > header p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.cls__failed {
  margin-bottom: 14px;
  color: var(--crit-text);
}

.cls__lost {
  margin-bottom: 16px;
  padding: 12px 16px;
  border-radius: 14px;
  font-size: 13.5px;
  line-height: 1.5;
  background: var(--warn-bg);
}

.clc {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 18px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  transition: background 0.2s, box-shadow 0.25s;
}

.clc:hover {
  background: var(--color-paper-white);
  box-shadow: var(--shadow-float);
}

.clc header {
  display: flex;
  align-items: center;
  gap: 10px;
}

.clc h2 {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  font-size: 16px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.clc p {
  font-size: 13.5px;
  line-height: 1.5;
}

.clc footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 4px 12px;
  margin-top: auto;
  padding-top: 10px;
  border-top: 1px solid var(--line);
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

@media (max-width: 639.98px) {
  .cls {
    padding: 18px 14px 56px;
  }
}
</style>
