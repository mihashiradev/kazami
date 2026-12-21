<script setup>
import { computed, ref, watch } from 'vue'
import { ArrowLeft, CornerDownLeft, Plus } from 'lucide-vue-next'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import { useMetrics } from '@backend/metrics'
import { useLabels } from '@/composables/useLabels'
import { normalize } from '@/lib/format'
import { selector } from '@/lib/promql/format'
import { t } from '@/i18n'

// Metric explorer: which metrics there are, what they mean, what labels
// and values they have. A click on a metric or a label value builds a ready query:
// counters are wrapped in rate(…[5m]) right away, to give a readable chart.
const emit = defineEmits(['use'])
const { catalog, status } = useMetrics()
const labels = useLabels()

const query = ref('')
const picked = ref(null)

// Large organizations have thousands of metrics: we show the start of the list, search finds the rest
const MAX_SHOWN = 300
const found = computed(() => {
  const q = normalize(query.value.trim())
  return catalog.value.filter((m) => !q || normalize(`${m.name} ${m.help}`).includes(q))
})
const groups = computed(() => {
  const out = new Map()
  for (const m of found.value.slice(0, MAX_SHOWN)) {
    if (!out.has(m.group)) out.set(m.group, [])
    out.get(m.group).push(m)
  }
  return [...out.entries()]
})

const details = computed(() => {
  const m = picked.value
  if (!m) return null
  return {
    ...m,
    labels: labels.names(m.name).map((l) => {
      const values = labels.values(m.name, l)
      return { name: l, values: values.slice(0, 12), more: Math.max(0, values.length - 12) }
    }),
  }
})
watch(picked, async (m) => {
  if (!m) return
  await labels.loadNames(m.name)
  await Promise.all(labels.names(m.name).map((l) => labels.loadValues(m.name, l)))
})

function queryFor(m, label, value) {
  const sel = selector(m.name, label, value)
  return m.type === 'counter' ? `rate(${sel}[5m])` : sel
}
const use = (q, mode) => emit('use', q, mode)
</script>

<template>
  <aside class="mbrowse" :aria-label="t('metrics.browser.label')">
    <template v-if="!details">
      <UiSearchInput v-model="query" size="sm" :placeholder="t('metrics.browser.find')" />
      <div class="mbrowse__scroll">
        <section v-for="[group, items] in groups" :key="group" class="mbrowse__group">
          <h3>{{ group }}</h3>
          <button v-for="m in items" :key="m.name" type="button" class="mbrowse__metric" @click="picked = m">
            <code>{{ m.name }}</code>
            <span :title="m.help">{{ m.help }}</span>
          </button>
        </section>
        <p v-if="found.length > MAX_SHOWN || status.truncated" class="mbrowse__empty">{{ t('metrics.browser.narrow') }}</p>
        <p v-if="status.failed" class="mbrowse__empty" role="alert">{{ status.failed }}</p>
        <p v-else-if="status.ready && !groups.length" class="mbrowse__empty">{{ catalog.length ? t('metrics.browser.nothing') : t('metrics.browser.empty') }}</p>
      </div>
    </template>

    <template v-else>
      <button type="button" class="mbrowse__back" @click="picked = null"><ArrowLeft :size="14" />{{ t('metrics.browser.all') }}</button>
      <div class="mbrowse__scroll">
        <h3 class="mbrowse__title"><code>{{ details.name }}</code></h3>
        <p class="mbrowse__help">
          <template v-if="details.help">{{ details.help }} · </template><span>{{ details.type === 'counter' ? t('metrics.browser.counterHint') : t('metrics.browser.gaugeHint') }}</span>
        </p>
        <div class="mbrowse__actions">
          <button type="button" @click="use(queryFor(details), 'replace')"><CornerDownLeft :size="13" />{{ t('metrics.browser.toCurrent') }}</button>
          <button type="button" @click="use(queryFor(details), 'add')"><Plus :size="13" />{{ t('metrics.browser.asNew') }}</button>
        </div>

        <section v-for="l in details.labels" :key="l.name" class="mbrowse__label">
          <h4>{{ l.name }}</h4>
          <div class="mbrowse__values">
            <button
              v-for="v in l.values"
              :key="v"
              type="button"
              :title="t('metrics.browser.queryTitle', { q: queryFor(details, l.name, v) })"
              @click="use(queryFor(details, l.name, v), 'replace')"
            >
              {{ v }}
            </button>
            <span v-if="l.more" class="mbrowse__more">{{ t('metrics.browser.more', { n: l.more }) }}</span>
          </div>
        </section>
      </div>
    </template>
  </aside>
</template>

<style scoped>
.mbrowse {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
  padding: 14px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.mbrowse__scroll {
  min-height: 0;
  overflow-y: auto;
  margin: 0 -6px;
  padding: 0 6px;
}

.mbrowse__group + .mbrowse__group {
  margin-top: 14px;
}

.mbrowse__group h3,
.mbrowse__label h4 {
  margin: 0 0 4px 6px;
  font-size: 11.5px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.mbrowse__metric {
  display: flex;
  flex-direction: column;
  gap: 1px;
  width: 100%;
  padding: 6px;
  border-radius: 8px;
  text-align: left;
  transition: background 0.12s;
}

.mbrowse__metric:hover {
  background: var(--color-paper-white);
}

code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  word-break: break-all;
}

/* Descriptions from exporters can be a paragraph long: two lines are enough in the list */
.mbrowse__metric span {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow-wrap: anywhere;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.mbrowse__back {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  align-self: flex-start;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.mbrowse__back:hover {
  color: var(--color-ink-black);
}

.mbrowse__title {
  margin: 0 0 4px;
  font-weight: 500;
}

.mbrowse__title code {
  font-size: 13px;
}

.mbrowse__help {
  font-size: 12.5px;
  color: var(--color-ink-soft);
}

.mbrowse__help span {
  color: var(--color-ash-gray);
}

.mbrowse__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 12px 0 16px;
}

.mbrowse__actions button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px;
  border-radius: 9999px;
  font-size: 12.5px;
  background: var(--color-paper-white);
  transition: background 0.15s;
}

.mbrowse__actions button:hover {
  background: var(--active-bg);
}

.mbrowse__label + .mbrowse__label {
  margin-top: 12px;
}

.mbrowse__values {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.mbrowse__values button {
  height: 22px;
  padding: 0 8px;
  border-radius: 6px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
  background: var(--color-paper-white);
  transition: background 0.12s;
}

.mbrowse__values button:hover {
  background: var(--active-bg);
}

.mbrowse__more,
.mbrowse__empty {
  align-self: center;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}
</style>
