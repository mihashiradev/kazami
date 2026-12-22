<script setup>
import { computed } from 'vue'
import { LayoutDashboard, Plus } from 'lucide-vue-next'
import { useDashboards } from '@backend/dashboards'
import { useAction } from '@/composables/useAction'
import { DASH_ICONS, colorValue, uid } from '@/lib/dashboards/look'
import { UNITS, freshWidget } from '@/lib/dashboards/widgets'
import { t } from '@/i18n'

// Which dashboard to add a chart from an answer to: one of those you can edit, or a new one
const props = defineProps({ chart: { type: Object, required: true } })
const emit = defineEmits(['done'])

const { list, ready, failed, scopes, create, addWidget } = useDashboards()
const { busy, error, run } = useAction()

const mine = computed(() =>
  list.value.filter((d) => scopes.value.some((s) => s.value === (d.project ?? null))).toSorted((a, b) => b.updatedAt - a.updatedAt),
)

function widget() {
  const w = freshWidget('timeseries', uid())
  w.title = props.chart.title
  w.data = { mode: 'promql', queries: [{ expr: props.chart.query, legend: props.chart.legend ?? '' }] }
  if (UNITS.some((u) => u.value === props.chart.widgetUnit)) w.options.unit = props.chart.widgetUnit
  return w
}
const pin = (id) =>
  run(async () => {
    if (id) await addWidget(id, widget())
    else {
      const look = { icon: 'dashboard', color: 'navy', tags: [], description: '', favorite: false }
      id = await create({ ...look, title: props.chart.title, project: scopes.value[0].value, widgets: [widget()] })
    }
    emit('done', id)
  })
</script>

<template>
  <div class="pin">
    <p class="pin__label">{{ t('ai.chart.pin') }}</p>
    <p v-if="failed || error" class="pin__err" role="alert">{{ failed || error }}</p>
    <p v-if="ready && !scopes.length" class="pin__none">{{ t('ai.chart.noDashboards') }}</p>
    <ul v-else class="pin__list">
      <li v-for="d in mine" :key="d.id">
        <button type="button" :disabled="busy" @click="pin(d.id)">
          <component :is="DASH_ICONS[d.icon] ?? LayoutDashboard" :size="14" :style="{ color: colorValue(d.color) }" aria-hidden="true" />
          <span>{{ d.title }}</span>
        </button>
      </li>
      <li v-if="scopes.length">
        <button type="button" :disabled="busy" @click="pin(null)"><Plus :size="14" aria-hidden="true" /><span>{{ t('ai.chart.newDashboard') }}</span></button>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.pin__label {
  padding: 6px 10px 4px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.pin__err,
.pin__none {
  padding: 4px 10px 8px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.pin__err {
  color: var(--status-crit);
}

.pin__list {
  max-height: 260px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}

.pin__list button {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
  transition: background 0.12s;
}

.pin__list button:hover:not(:disabled) {
  background: var(--hover-bg);
}

.pin__list svg {
  flex: none;
}

.pin__list span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
