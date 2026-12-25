<script setup>
import { computed, watch } from 'vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useScrapeTargets } from '@backend/sources'
import { exporterPort, groupText } from '@/lib/exporters'
import { t } from '@/i18n'

// What to scrape and who does it: the hub or the agent on a host. The agent sees the containers and addresses of its
// server, so there is no need to open a port to the outside.
const form = defineModel('form', { type: Object, required: true })
defineProps({ fields: { type: Object, default: () => ({}) }, saved: { type: Boolean, default: false } })

const { hosts, containers } = useScrapeTargets()
const REASONS = { old: t('sources.scrape.hostOld'), off: t('sources.scrape.hostOff') }
const hostOptions = computed(() => hosts.value.map((h) => ({ value: h.name, label: h.reason ? `${h.name} — ${REASONS[h.reason]}` : h.name, disabled: !!h.reason && h.name !== form.value.host })))
const usable = computed(() => hosts.value.filter((h) => !h.reason))
const here = computed(() => containers.value.filter((c) => c.host === form.value.host))
const containerOptions = computed(() => {
  const list = here.value.map((c) => ({ value: c.group, label: `${groupText(c.group)} — ${c.image}` }))
  // The container may no longer exist, but the source remembers it
  if (form.value.container && !list.some((o) => o.value === form.value.container)) list.unshift({ value: form.value.container, label: groupText(form.value.container) })
  return list
})

function pickContainer(group) {
  const f = form.value
  const c = here.value.find((x) => x.group === group)
  f.container = group
  f.port = c ? (exporterPort(c.image) ?? c.ports[0] ?? '') : ''
}
function pickHost(name) {
  form.value.host = name
  pickContainer(here.value[0]?.group ?? '')
}
watch(
  () => [form.value.by, hosts.value.length],
  () => {
    if (form.value.by === 'host' && !form.value.host && usable.value.length) pickHost(usable.value[0].name)
  },
  { immediate: true },
)
</script>

<template>
  <div class="scrape">
    <div v-if="hosts.length || form.by === 'host'" class="scrape__row">
      <div class="k-field scrape__fit">
        <span>{{ t('sources.scrape.by') }}</span>
        <UiSegmented
          v-model="form.by"
          :options="[
            { value: 'hub', label: t('sources.scrape.byHub') },
            { value: 'host', label: t('sources.scrape.byHost') },
          ]"
          size="sm"
          :label="t('sources.scrape.by')"
        />
      </div>
      <template v-if="form.by === 'host'">
        <label class="k-field">
          <span>{{ t('sources.scrape.host') }}</span>
          <UiSelect :model-value="form.host" :options="hostOptions" @update:model-value="pickHost" />
        </label>
        <div class="k-field scrape__fit">
          <span>{{ t('sources.scrape.what') }}</span>
          <UiSegmented
            v-model="form.what"
            :options="[
              { value: 'container', label: t('sources.scrape.container') },
              { value: 'address', label: t('sources.scrape.address') },
            ]"
            size="sm"
            :label="t('sources.scrape.what')"
          />
        </div>
      </template>
    </div>

    <div v-if="form.by === 'host' && form.what === 'container'" class="scrape__row">
      <label class="k-field scrape__grow">
        <span>{{ t('sources.scrape.container') }}</span>
        <UiSelect :model-value="form.container" :options="containerOptions" @update:model-value="pickContainer" />
      </label>
      <label class="k-field scrape__port">
        <span>{{ t('sources.scrape.port') }}</span>
        <input v-model.number="form.port" type="number" min="1" max="65535" class="k-input is-mono" placeholder="9100" />
      </label>
      <label class="k-field scrape__path">
        <span>{{ t('sources.scrape.path') }}</span>
        <input v-model="form.path" class="k-input is-mono" placeholder="/metrics" spellcheck="false" />
      </label>
    </div>
    <label v-else class="k-field">
      <span>{{ t('sources.wizard.metricsUrl') }}</span>
      <input v-model="form.url" class="k-input is-mono" :placeholder="form.by === 'host' ? 'http://127.0.0.1:9100/metrics' : 'http://10.0.2.15:9100/metrics'" spellcheck="false" />
    </label>
    <p v-if="form.by === 'host'" class="scrape__hint">{{ form.what === 'container' ? t('sources.scrape.containerHint') : t('sources.scrape.addressHint') }}</p>

    <div class="scrape__row">
      <slot />
      <div class="k-field scrape__fit">
        <span>{{ t('sources.wizard.scrapeEvery') }}</span>
        <UiSegmented
          v-model="form.interval"
          :options="[
            { value: 15, label: t('sources.units.sec', { n: 15 }) },
            { value: 30, label: t('sources.units.sec', { n: 30 }) },
            { value: 60, label: t('format.min', { n: 1 }) },
          ]"
          size="sm"
          :label="t('sources.wizard.interval')"
        />
      </div>
      <label class="k-field">
        <span>{{ t('sources.scrape.auth') }}</span>
        <UiSelect
          v-model="form.auth"
          :options="[
            { value: 'none', label: t('sources.scrape.authNone') },
            { value: 'basic', label: t('sources.scrape.authBasic') },
            { value: 'bearer', label: t('sources.scrape.authBearer') },
          ]"
        />
      </label>
    </div>
    <div v-if="form.auth !== 'none'" class="scrape__row">
      <label v-if="form.auth === 'basic'" class="k-field">
        <span>{{ t('sources.scrape.username') }}</span>
        <input v-model="form.username" class="k-input" autocomplete="off" spellcheck="false" />
      </label>
      <label class="k-field">
        <span>{{ form.auth === 'basic' ? t('sources.scrape.password') : t('sources.scrape.token') }}</span>
        <input v-model="form.secret" type="password" class="k-input" autocomplete="new-password" :placeholder="saved ? t('sources.scrape.secretKept') : ''" />
      </label>
    </div>
    <p v-for="(text, name) in fields" :key="name" class="scrape__err" role="alert">{{ text }}</p>
  </div>
</template>

<style scoped>
.scrape {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.scrape__row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 14px;
}

.scrape__row > .k-field {
  flex: 1 1 180px;
}

.scrape__row > .scrape__fit {
  flex: 0 0 auto;
}

.scrape__row > .scrape__grow {
  flex: 3 1 260px;
}

.scrape__row > .scrape__port {
  flex: 0 1 100px;
}

.scrape__row > .scrape__path {
  flex: 1 1 150px;
}

.scrape__hint {
  margin-top: -8px;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.scrape__err {
  font-size: 12.5px;
  color: var(--status-crit);
}
</style>
