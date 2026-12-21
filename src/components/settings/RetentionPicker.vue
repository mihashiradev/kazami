<script setup>
import { computed, ref } from 'vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { useAction } from '@/composables/useAction'
import { t } from '@/i18n'

// Retention period. When it gets shorter, old data is deleted,
// so the hub asks to confirm (confirm_required), and we ask right here.
const props = defineProps({
  value: { type: Number, required: true },
  options: { type: Array, required: true }, // days or { value, label }
  save: { type: Function, required: true }, // (days, confirmed) => Promise
  label: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
})

const choices = computed(() => {
  const list = props.options.map((o) => (typeof o === 'number' ? { value: o, label: t('settings.daysShort', { n: o }) } : o))
  // The period could have been set through the API and not be in this list
  if (!list.some((o) => o.value === props.value)) list.push({ value: props.value, label: t('settings.daysShort', { n: props.value }) })
  return list
})

const saving = useAction()
const asking = ref(null) // { days, text } — waiting for confirmation
async function pick(days, confirm = false) {
  if (days === props.value) return void (asking.value = null)
  await saving.run(async () => {
    try {
      await props.save(days, confirm)
      asking.value = null
    } catch (e) {
      if (e.code !== 'confirm_required') throw e
      asking.value = { days, text: e.message }
    }
  })
}
</script>

<template>
  <div class="ret">
    <fieldset :disabled="disabled || saving.busy.value">
      <UiSegmented :model-value="value" :options="choices" size="sm" :label="label" @update:model-value="(v) => pick(v)" />
    </fieldset>
    <div v-if="asking" class="ret__ask" role="alert">
      <p><b>{{ choices.find((o) => o.value === asking.days)?.label }}.</b> {{ asking.text }}</p>
      <UiButton variant="primary" size="sm" :disabled="saving.busy.value" @click="pick(asking.days, true)">{{ t('settings.data.shorten') }}</UiButton>
      <UiButton variant="ghost" size="sm" @click="asking = null">{{ t('common.cancel') }}</UiButton>
    </div>
    <p v-if="saving.error.value" class="ret__err" role="alert">{{ saving.error.value }}</p>
  </div>
</template>

<style scoped>
.ret {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.ret fieldset {
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
}

.ret__ask {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  max-width: 460px;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 13px;
  background: color-mix(in srgb, var(--status-warn) 12%, transparent);
}

.ret__ask p {
  flex: 1 1 200px;
}

.ret__ask b {
  font-weight: 500;
}

.ret__err {
  font-size: 12.5px;
  color: var(--status-crit);
}
</style>
