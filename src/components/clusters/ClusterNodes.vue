<script setup>
import UiMeter from '@/components/ui/UiMeter.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { nodeState, roleText, say } from '@/lib/clusters'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// Cluster servers. Where there is an agent: load and a link to the host page
defineProps({ nodes: { type: Array, required: true }, kind: { type: String, default: '' } })
</script>

<template>
  <div class="cn">
    <div class="cn__head" aria-hidden="true">
      <span>{{ say(kind, 'col.server') }}</span><span>{{ t('clusters.col.role') }}</span><span>{{ t('clusters.col.state') }}</span><span>CPU</span><span>{{ t('hosts.chart.memory') }}</span><span class="is-num">{{ say(kind, 'col.containers') }}</span>
    </div>
    <component :is="n.host ? 'RouterLink' : 'div'" v-for="n in nodes" :key="n.id" :to="n.host ? `/hosts/${n.host}` : undefined" class="cn__row">
      <span class="cn__name"><UiStatusDot :status="nodeState(n, kind).dot" /><b>{{ n.name }}</b><small class="tnum">{{ n.ip }}</small></span>
      <span>{{ roleText(n, kind) }}</span>
      <span :class="`is-${nodeState(n, kind).tone}`">{{ nodeState(n, kind).label }}</span>
      <template v-if="n.row?.cpu != null || n.row?.mem != null">
        <span class="cn__load"><i class="cn__k">CPU</i><UiMeter :value="n.row.cpu ?? 0" :show-value="false" /><b class="tnum">{{ num(n.row.cpu) }} %</b></span>
        <span class="cn__load"><i class="cn__k">{{ t('hosts.chart.memory') }}</i><UiMeter :value="n.row.mem ?? 0" :show-value="false" /><b class="tnum">{{ num(n.row.mem) }} %</b></span>
      </template>
      <span v-else class="cn__none">{{ t(n.host ? 'clusters.col.silent' : 'clusters.col.noAgent') }}</span>
      <span class="is-num tnum"><i class="cn__k">{{ say(kind, 'col.containers') }}</i>{{ n.tasks }}</span>
    </component>
  </div>
</template>

<style scoped src="./table.css"></style>
<style scoped>
.cn__head,
.cn__row {
  grid-template-columns: minmax(190px, 1.6fr) minmax(110px, 0.8fr) minmax(120px, 0.9fr) minmax(130px, 1fr) minmax(130px, 1fr) 92px;
}

.cn__none {
  grid-column: span 2;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}
</style>
