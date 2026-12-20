<script setup>
import { computed, ref, watch } from 'vue'
import { RefreshCw } from 'lucide-vue-next'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { localeTag, t } from '@/i18n'

// Period and auto-refresh. show: 'all' | 'period' | 'refresh'
defineProps({ show: { type: String, default: 'all' } })

const tel = useTelemetry()
const { state } = tel

const options = tel.PERIODS.map((p) => ({ value: p.key, label: p.label }))
const period = computed({
  get: () => state.period,
  set: (v) => tel.setPeriod(v),
})

const time = computed(() =>
  state.updatedAt.toLocaleTimeString(localeTag(), { hour: '2-digit', minute: '2-digit', second: '2-digit' }),
)

// The icon makes a short turn on each data update
const spinning = ref(false)
watch(
  () => state.updatedAt,
  () => {
    spinning.value = true
    setTimeout(() => (spinning.value = false), 700)
  },
)
</script>

<template>
  <div class="telemetry-controls">
    <UiSegmented v-if="show !== 'refresh'" v-model="period" :options="options" size="sm" :label="t('time.period')" />
    <UiButton
      v-if="show !== 'period'"
      :class="{ 'is-off': !state.autoRefresh }"
      :aria-pressed="state.autoRefresh"
      :title="state.autoRefresh ? t('time.refresh.updatedAt', { time }) : t('time.refresh.enable')"
      @click="state.autoRefresh = !state.autoRefresh"
    >
      <RefreshCw :class="{ 'is-spinning': spinning }" />
      <span class="hide-sm tnum">{{ state.autoRefresh ? t('time.refresh.auto', { s: tel.REFRESH_MS / 1000 }) : t('time.refresh.paused') }}</span>
    </UiButton>
  </div>
</template>

<style scoped>
.telemetry-controls {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.is-off :deep(svg) {
  color: var(--color-smoke-gray);
}

.is-spinning {
  animation: spin 0.7s var(--ease-out);
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
