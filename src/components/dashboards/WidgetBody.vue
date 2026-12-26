<script setup>
import { computed, ref, watch } from 'vue'
import { useWidgetData } from '@backend/dashboards'
import { useElementSize } from '@/composables/useElementSize'
import { typeInfo } from '@/lib/dashboards/widgets'
import { t } from '@/i18n'
import WTimeseries from './widgets/WTimeseries.vue'
import WStat from './widgets/WStat.vue'
import WGauge from './widgets/WGauge.vue'
import WBarGauge from './widgets/WBarGauge.vue'
import WTable from './widgets/WTable.vue'
import WPie from './widgets/WPie.vue'
import WStatusGrid from './widgets/WStatusGrid.vue'
import WAlerts from './widgets/WAlerts.vue'
import WLogs from './widgets/WLogs.vue'
import WText from './widgets/WText.vue'

// Widget content: computes the data from the queries and picks the rendering by type.
// Used both on the dashboard and in the wizard preview.
const props = defineProps({
  widget: { type: Object, required: true },
  vars: { type: Object, default: () => ({}) }, // null means the values are not known yet
})
const emit = defineEmits(['data'])

const box = ref(null)
const { height } = useElementSize(box)

const METRIC_VIEWS = { timeseries: WTimeseries, stat: WStat, gauge: WGauge, bargauge: WBarGauge, table: WTable, pie: WPie, statusgrid: WStatusGrid }
const isMetrics = computed(() => typeInfo(props.widget.type).data === 'metrics')
const data = useWidgetData(() => props.widget, () => props.vars)
watch(data, (v) => emit('data', v), { immediate: true })
</script>

<template>
  <div ref="box" class="wbody">
    <template v-if="isMetrics">
      <p v-if="!data" class="wbody__wait" aria-busy="true" />
      <p v-else-if="data.error" class="wbody__msg is-error">{{ data.error }}</p>
      <p v-else-if="data.empty" class="wbody__msg">{{ t('dashboards.w.noData') }}</p>
      <component :is="METRIC_VIEWS[widget.type]" v-else-if="height" :data="data" :options="widget.options" :height="height" />
    </template>
    <WAlerts v-else-if="widget.type === 'alerts'" :options="widget.options" />
    <WLogs v-else-if="widget.type === 'logs'" :options="widget.options" :vars="vars" />
    <WText v-else-if="widget.type === 'text'" :options="widget.options" />
  </div>
</template>

<style scoped>
.wbody {
  position: relative;
  height: 100%;
  min-height: 0;
  min-width: 0;
}

.wbody__msg {
  display: grid;
  place-items: center;
  height: 100%;
  padding: 0 12px;
  font-size: 12.5px;
  text-align: center;
  overflow-wrap: anywhere;
  color: var(--color-slate-gray);
}

.wbody__msg.is-error {
  color: var(--status-crit);
}
</style>
