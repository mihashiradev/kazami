<script setup>
import { computed, ref, watch } from 'vue'
import { CalendarRange, RefreshCw } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { RANGES, REFRESH_MS, useTimeRange } from '@/composables/useTimeRange'
import { clockSec, fromInput, stamp, toInput } from '@/lib/time'
import { t } from '@/i18n'

// Chart period: ready ranges, a custom "from – to" and auto-refresh
defineProps({ show: { type: String, default: 'all' } }) // all | period | refresh
const time = useTimeRange()
const { state, range, live } = time

const options = RANGES.map((r) => ({ value: r.key, label: r.label }))
const key = computed({ get: () => state.key, set: time.set })

// ——— Custom period ———
const open = ref(false)
const from = ref('')
const to = ref('')
const wrong = ref(false)
watch(open, (v) => {
  if (!v) return
  from.value = toInput(range.value.from)
  to.value = toInput(range.value.to)
  wrong.value = false
})
function apply() {
  wrong.value = !time.setCustom(fromInput(from.value), fromInput(to.value))
  if (!wrong.value) open.value = false
}

const refreshTitle = computed(() =>
  state.autoRefresh ? t('time.refresh.updatedAt', { time: clockSec(state.now) }) : t('time.refresh.enable'),
)
</script>

<template>
  <div class="trange">
    <UiSegmented v-if="show !== 'refresh'" v-model="key" :options="options" size="sm" :label="t('time.period')" />
    <UiPopover v-if="show !== 'refresh'" v-model:open="open" :width="272" align="end">
      <template #trigger="{ toggle }">
        <UiButton size="sm" :variant="live ? 'quiet' : 'ghost'" :title="t('time.range.custom')" :aria-expanded="open" @click="toggle">
          <CalendarRange />
          <span v-if="!live" class="tnum">{{ stamp(state.from) }} — {{ stamp(state.to) }}</span>
        </UiButton>
      </template>
      <form class="trange__form" @submit.prevent="apply">
        <label class="k-field">
          <span>{{ t('time.range.from') }}</span>
          <input v-model="from" class="k-input tnum" type="datetime-local" required />
        </label>
        <label class="k-field">
          <span>{{ t('time.range.to') }}</span>
          <input v-model="to" class="k-input tnum" type="datetime-local" required />
        </label>
        <p v-if="wrong" class="trange__err" role="alert">{{ t('time.range.wrong') }}</p>
        <UiButton type="submit" variant="primary" size="sm">{{ t('time.range.apply') }}</UiButton>
      </form>
    </UiPopover>
    <UiButton
      v-if="live && show !== 'period'"
      :class="{ 'is-off': !state.autoRefresh }"
      :aria-pressed="state.autoRefresh"
      :title="refreshTitle"
      @click="state.autoRefresh = !state.autoRefresh"
    >
      <RefreshCw />
      <span class="hide-sm tnum">{{ state.autoRefresh ? t('time.refresh.auto', { s: REFRESH_MS / 1000 }) : t('time.refresh.paused') }}</span>
    </UiButton>
  </div>
</template>

<style scoped>
.trange {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.trange__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 8px;
}

.trange__err {
  font-size: 12.5px;
  color: var(--status-crit);
}

.is-off :deep(svg) {
  color: var(--color-smoke-gray);
}
</style>
