<script setup>
import { computed, ref } from 'vue'
import { ChartSpline, ListFilter, Trash2 } from 'lucide-vue-next'
import { countedProject } from '@backend/logCounts'
import { useLogMetrics, useSavedQueries } from '@backend/logResults'
import UiButton from '@/components/ui/UiButton.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import { useAction } from '@/composables/useAction'
import { choiceLink } from '@/lib/logCount'
import { metricLink } from '@/lib/logMetric'
import { t } from '@/i18n'

// Saved queries and metrics counted from logs
const open = ref(false)
const saved = useSavedQueries()
const metrics = useLogMetrics()
const { busy, error, clear, run } = useAction()

const sure = ref('') // what is about to be deleted: a second click deletes
const failed = computed(() => error.value || saved.failed.value || metrics.failed.value)
function remove(from, id) {
  clear()
  if (sure.value !== id) return void (sure.value = id)
  sure.value = ''
  run(() => from.remove(id))
}
const placeOf = (q) => (q.personal ? t('logs.saved.mine') : q.project ? countedProject(q.project) : t('logs.saved.everyone'))
const linkOf = (q) => choiceLink(q.choice, q.view ? { view: q.view } : {})
const textOf = ({ query, level, type, project, host, name }) =>
  [query, ...Object.entries({ level, type, project, host, name }).filter(([, v]) => v?.length).map(([k, v]) => `${k}: ${v.join(', ')}`)].filter(Boolean).join(' · ')
</script>

<template>
  <UiPopover v-model:open="open" :width="360" align="end" class="lsaved">
    <template #trigger="{ toggle }">
      <UiButton variant="ghost" size="sm" type="button" :aria-expanded="open" aria-haspopup="dialog" @click="((sure = ''), toggle())"><ListFilter />{{ t('logs.saved.title') }}</UiButton>
    </template>
    <template #default="{ close }">
      <div class="lsaved__box">
        <p v-if="failed" class="lsaved__error" role="alert">{{ failed }}</p>
        <h3>{{ t('logs.saved.queries') }}</h3>
        <p v-if="!saved.list.value.length" class="lsaved__none">{{ t('logs.saved.noQueries') }}</p>
        <ul>
          <li v-for="q in saved.list.value" :key="q.id">
            <RouterLink :to="linkOf(q)" @click="close">
              <b>{{ q.name }}</b>
              <small>{{ placeOf(q) }} · <code>{{ textOf(q.choice) || t('logs.saved.all') }}</code></small>
            </RouterLink>
            <button v-if="q.canEdit" type="button" :class="{ 'is-sure': sure === q.id }" :disabled="busy" :aria-label="t('logs.saved.remove', { name: q.name })" @click="remove(saved, q.id)">
              <template v-if="sure === q.id">{{ t('logs.saved.sure') }}</template><Trash2 v-else :size="14" />
            </button>
          </li>
        </ul>
        <template v-if="metrics.list.value.length">
          <h3>{{ t('logs.saved.metrics') }}</h3>
          <ul>
            <li v-for="m in metrics.list.value" :key="m.id">
              <RouterLink :to="metricLink(m)" @click="close">
                <b class="is-mono"><ChartSpline :size="13" />{{ m.name }}</b>
                <small>{{ countedProject(m.project ?? '') }} · <code>{{ textOf(m.choice) }}</code></small>
                <small v-if="m.full || m.error" class="lsaved__error">{{ m.full ? t('logs.metric.full', { n: m.series }) : m.error }}</small>
              </RouterLink>
              <button v-if="m.canEdit" type="button" :class="{ 'is-sure': sure === m.id }" :disabled="busy" :aria-label="t('logs.saved.remove', { name: m.name })" @click="remove(metrics, m.id)">
                <template v-if="sure === m.id">{{ t('logs.saved.sure') }}</template><Trash2 v-else :size="14" />
              </button>
            </li>
          </ul>
        </template>
      </div>
    </template>
  </UiPopover>
</template>

<style scoped>
.lsaved__box {
  max-height: min(460px, 70dvh);
  padding: 4px;
  overflow-y: auto;
}

.lsaved__box h3 {
  padding: 6px 8px;
  font-size: 11.5px;
  font-weight: 400;
  color: var(--color-ash-gray);
}

.lsaved__box ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.lsaved__box li {
  display: flex;
  align-items: center;
  gap: 4px;
  border-radius: 10px;
}

.lsaved__box li:hover {
  background: var(--hover-bg);
}

.lsaved__box a {
  flex: 1;
  min-width: 0;
  padding: 7px 8px;
}

.lsaved__box b {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.lsaved__box b.is-mono {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.lsaved__box b svg {
  flex: none;
}

.lsaved__box small {
  display: block;
  overflow: hidden;
  font-size: 12px;
  color: var(--color-ash-gray);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.lsaved__box small.lsaved__error {
  white-space: normal;
}

.lsaved__box code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11px;
}

.lsaved__box li > button {
  flex: none;
  min-width: 30px;
  height: 30px;
  margin-right: 4px;
  padding: 0 8px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.lsaved__box li > button:hover {
  background: var(--active-bg);
}

.lsaved__box li > button.is-sure {
  color: var(--status-crit);
}

.lsaved__none {
  padding: 2px 8px 8px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.lsaved__error {
  padding: 2px 8px;
  font-size: 12.5px;
  color: var(--status-crit) !important;
}

.lsaved__box a .lsaved__error {
  padding: 0;
}
</style>
