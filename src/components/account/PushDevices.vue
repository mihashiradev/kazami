<script setup>
import { computed, ref } from 'vue'
import { usePush } from '@backend/push'
import SettingRow from '@/components/settings/SettingRow.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction, useLoad } from '@/composables/useAction'
import { agoText } from '@/lib/format'
import { t } from '@/i18n'

// Notifications on a phone or computer screen. The switch is about this browser,
// the list below it is about all of the person's devices.
const { devices, here, problem, load, enable, remove, test } = usePush()
const { failed } = useLoad(load)
const { busy, error, run } = useAction()
const sent = ref('') // where the test message went
const enabling = ref(false)

const on = computed({
  get: () => !!here.value,
  set: (v) =>
    act(async () => {
      if (!v) return remove(here.value.id)
      enabling.value = true
      await enable()
        .catch((e) => {
          throw e.reason ? new Error(t(`profile.notify.pushWhy.${e.reason}`)) : e
        })
        .finally(() => (enabling.value = false))
    }),
})
const hint = computed(() => {
  if (enabling.value) return t('profile.notify.pushWait')
  return problem.value && !here.value ? t(`profile.notify.pushWhy.${problem.value}`) : t('profile.notify.pushHint')
})
function act(action) {
  sent.value = ''
  return run(action)
}
const check = (d) =>
  act(async () => {
    const refused = await test(d.id)
    if (refused) throw new Error(refused)
    sent.value = d.id
  })
const stateOf = (d) => {
  if (sent.value === d.id) return t('profile.notify.pushSent')
  if (d.lastError) return t('profile.notify.pushFailed', { error: d.lastError })
  return d.lastAt ? t('profile.notify.pushLast', { ago: agoText(d.lastAt) }) : t('profile.notify.pushNever')
}
</script>

<template>
  <SettingRow :label="t('profile.notify.push')" :hint="hint">
    <UiSwitch v-model="on" :disabled="busy || (!here && !!problem)" :aria-label="t('profile.notify.push')" />
  </SettingRow>
  <ul v-if="devices.length" class="devlinks">
    <li v-for="d in devices" :key="d.id">
      <span class="devlinks__text">
        <b>{{ d.device || t('profile.notify.pushUnknown') }}<template v-if="d.id === here?.id"> · {{ t('profile.notify.pushHere') }}</template></b>
        <small :class="{ 'is-err': d.lastError && sent !== d.id }" aria-live="polite">{{ stateOf(d) }}</small>
      </span>
      <span class="devlinks__acts">
        <UiButton variant="ghost" size="sm" :disabled="busy" @click="check(d)">{{ t('profile.notify.pushTest') }}</UiButton>
        <UiButton variant="quiet" size="sm" :disabled="busy" @click="act(() => remove(d.id))">{{ t('profile.notify.pushRemove') }}</UiButton>
      </span>
    </li>
  </ul>
  <p v-if="error || failed" class="devlinks__err" role="alert">{{ error || failed }}</p>
</template>

<style scoped src="./devlinks.css"></style>
