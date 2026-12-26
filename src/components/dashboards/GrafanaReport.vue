<script setup>
import { computed, ref, watch } from 'vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { grafanaNote } from '@/lib/dashboards/grafanaNotes'
import { t } from '@/i18n'

// What became of the panels of a Grafana dashboard: none disappears silently.
const props = defineProps({ report: { type: Object, required: true } })

const RESULTS = ['none', 'partial', 'full'] // what is worth a look comes first
const of = (result) => props.report.panels.filter((p) => p.result === result)
const tabs = computed(() => RESULTS.map((value) => ({ value, n: of(value).length })).filter((x) => x.n))
const options = computed(() => tabs.value.map(({ value, n }) => ({ value, label: `${t(`dashboards.grafana.result.${value}`)} · ${n}` })))
const tab = ref('')
watch(() => props.report, () => (tab.value = tabs.value[0]?.value ?? ''), { immediate: true })
</script>

<template>
  <section class="grep">
    <h3>{{ t('dashboards.grafana.title') }}</h3>
    <UiSegmented v-if="options.length > 1" v-model="tab" :options="options" size="sm" :label="t('dashboards.grafana.title')" />
    <p v-else-if="options.length" class="grep__one">{{ t(`dashboards.grafana.all.${tab}`, report.panels.length) }}</p>
    <ul v-if="options.length > 1 || tab !== 'full'" class="grep__list" :class="`is-${tab}`">
      <li v-for="(p, i) in of(tab)" :key="i">
        <b>{{ p.title || t('dashboards.grafana.untitled') }}</b>
        <small v-for="n in p.notes" :key="n.code + n.name">{{ grafanaNote(n) }}</small>
      </li>
    </ul>
  </section>

  <section v-if="report.notes.length" class="grep">
    <h3>{{ t('dashboards.grafana.whole') }}</h3>
    <ul class="grep__list is-plain">
      <li v-for="n in report.notes" :key="n.code + n.name"><small>{{ grafanaNote(n) }}</small></li>
    </ul>
  </section>
</template>

<style scoped>
.grep {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
}

.grep h3 {
  font-size: 13.5px;
  font-weight: 500;
}

.grep__one {
  margin-top: -6px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.grep__list {
  display: flex;
  flex-direction: column;
  align-self: stretch;
  gap: 10px;
  max-height: 290px;
  overflow-y: auto;
}

.grep__list li {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 1px;
  padding-left: 15px;
}

.grep__list li::before {
  content: '';
  position: absolute;
  top: 7px;
  left: 1px;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--status-ok);
}

.grep__list.is-partial li::before {
  background: var(--status-warn);
}

.grep__list.is-none li::before,
.grep__list.is-plain li::before {
  background: var(--color-smoke-gray);
}

.grep__list b {
  font-size: 13px;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.grep__list small {
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}
</style>
