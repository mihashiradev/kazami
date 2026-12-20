<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import FleetSummary from '@/components/widgets/FleetSummary.vue'
import RecentEvents from '@/components/widgets/RecentEvents.vue'
import HostMetricsWidget from '@/components/widgets/HostMetricsWidget.vue'
import AlertsCard from '@/components/widgets/AlertsCard.vue'
import ContainersCard from '@/components/widgets/ContainersCard.vue'
import ChannelsCard from '@/components/widgets/ChannelsCard.vue'
import SourcesCard from '@/components/widgets/SourcesCard.vue'
import ProjectSection from '@/components/widgets/ProjectSection.vue'
import MetricStat from './widgets/MetricStat.vue'
import MetricChart from './widgets/MetricChart.vue'
import TopHosts from './widgets/TopHosts.vue'
import HostMap from './widgets/HostMap.vue'
import HostWidget from './widgets/HostWidget.vue'
import ProjectWidget from './widgets/ProjectWidget.vue'
import LogErrors from './widgets/LogErrors.vue'
import LinksWidget from './widgets/LinksWidget.vue'
import NoteWidget from './widgets/NoteWidget.vue'
import { widgetInfo } from '@/lib/overview/catalog'

// One widget of the custom Overview by its type
const props = defineProps({ widget: { type: Object, required: true } })

const VIEWS = {
  fleet: FleetSummary,
  events: RecentEvents,
  hostMetrics: HostMetricsWidget,
  alerts: AlertsCard,
  containers: ContainersCard,
  channels: ChannelsCard,
  sources: SourcesCard,
  projects: ProjectSection,
  metricStat: MetricStat,
  metricChart: MetricChart,
  topHosts: TopHosts,
  hostMap: HostMap,
  host: HostWidget,
  project: ProjectWidget,
  logErrors: LogErrors,
  links: LinksWidget,
  note: NoteWidget,
}
const info = computed(() => widgetInfo(props.widget.type))
const view = computed(() => VIEWS[props.widget.type])
// Recent events on the classic Overview stand without a backing; here they need a card
const wrap = computed(() => props.widget.type === 'events')
</script>

<template>
  <UiCard v-if="wrap" class="ow">
    <component :is="view" />
  </UiCard>
  <component :is="view" v-else-if="view" class="ow" :options="info.fields ? widget.options : undefined" />
</template>

<style scoped>
.ow {
  height: 100%;
}
</style>
