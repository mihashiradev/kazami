<script setup>
import UiTagsInput from '@/components/ui/UiTagsInput.vue'
import { LEVELS, LEVEL_LABEL } from '@/lib/logFields'
import { t } from '@/i18n'

// Where the rule looks for lines: levels, containers, services and hosts
const log = defineModel({ type: Object, required: true })
defineProps({ fields: { type: Object, default: () => ({}) } })

function toggleLevel(l) {
  const i = log.value.level.indexOf(l)
  if (i >= 0) log.value.level.splice(i, 1)
  else log.value.level.push(l)
}
</script>

<template>
  <div class="k-field">
    <span>{{ t('alerts.log.levels') }} <small>— {{ t('alerts.log.levelsHint') }}</small></span>
    <div class="rsrc__levels" role="group" :aria-label="t('alerts.log.levels')">
      <button v-for="l in LEVELS" :key="l" type="button" :aria-pressed="log.level.includes(l)" @click="toggleLevel(l)">{{ LEVEL_LABEL[l] }}</button>
    </div>
  </div>

  <div class="rsrc__grid">
    <div class="k-field">
      <span>{{ t('alerts.log.names') }}</span>
      <UiTagsInput v-model="log.name" :placeholder="log.name.length ? '' : t('alerts.log.any')" />
      <small v-if="fields.name && log.name.length" class="rsrc__error">{{ fields.name }}</small>
    </div>
    <div class="k-field">
      <span>{{ t('alerts.log.hosts') }}</span>
      <UiTagsInput v-model="log.host" :placeholder="log.host.length ? '' : t('alerts.log.any')" />
    </div>
  </div>
</template>

<style scoped>
.rsrc__error {
  color: var(--status-crit) !important;
}

.rsrc__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.rsrc__levels {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.rsrc__levels button {
  height: 28px;
  padding: 0 12px;
  border-radius: 9999px;
  font-size: 12.5px;
  color: var(--color-ink-soft);
  background: var(--surface-card-mist);
}

.rsrc__levels button:hover {
  background: var(--active-bg);
}

.rsrc__levels button[aria-pressed='true'] {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
}

@media (max-width: 899.98px) {
  .rsrc__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
