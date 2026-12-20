<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import WLogs from '@/components/dashboards/widgets/WLogs.vue'
import { t } from '@/i18n'

// Latest errors in the logs, across the fleet or for one host
const props = defineProps({ options: { type: Object, required: true } })
const opts = computed(() => ({
  levels: (props.options.levels || 'error').split(','),
  host: props.options.host || '',
  limit: 40,
}))
</script>

<template>
  <UiCard class="logerr" :aria-label="t('overview.catalog.widgets.logErrors.name')">
    <UiCardHeader :title="options.host ? t('overview.catalog.titles.logErrorsHost', { host: options.host }) : t('overview.catalog.widgets.logErrors.name')">
      <span class="logerr__note">{{ opts.levels.length > 1 ? t('overview.w.logErrors.both') : t('overview.w.logErrors.errorsOnly') }}</span>
    </UiCardHeader>
    <div class="logerr__body">
      <WLogs :options="opts" />
    </div>
  </UiCard>
</template>

<style scoped>
.logerr {
  gap: 10px;
}

.logerr__note {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.logerr__body {
  height: 240px;
  min-height: 0;
}
</style>
