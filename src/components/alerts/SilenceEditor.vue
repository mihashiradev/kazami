<script setup>
import { computed, ref, watch } from 'vue'
import { BellOff, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import MatchersEditor from './MatchersEditor.vue'
import AlertLabels from './AlertLabels.vue'
import { useAlerting } from '@backend/alerting'
import { useAction } from '@/composables/useAction'
import { matchLabels } from '@/lib/alerting'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// Silence: mutes notifications for alerts with matching labels for a while.
// Alerts are still evaluated and shown in the list, they just do not wake people.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  silence: { type: Object, default: null }, // editing
  preset: { type: Array, default: null }, // conditions from the alert
})

const al = useAlerting()
const { busy, error, run } = useAction()
const draft = ref(null)
const DURATIONS = [
  { value: 30, label: t('format.min', { n: 30 }) },
  { value: 60, label: t('format.h', { n: 1 }) },
  { value: 240, label: t('format.h', { n: 4 }) },
  { value: 1440, label: t('alerts.silence.day') },
  { value: 10080, label: t('alerts.silence.week') },
]

watch(open, (v) => {
  if (!v) return
  error.value = ''
  al.loadHints()
  if (props.silence) {
    draft.value = { ...JSON.parse(JSON.stringify(props.silence)), minutes: null }
  } else {
    draft.value = {
      matchers: props.preset ? JSON.parse(JSON.stringify(props.preset)) : [{ label: 'host', op: '=', value: '' }],
      minutes: 60,
      comment: '',
    }
  }
}, { immediate: true })

const endsAt = computed(() => (draft.value?.minutes ? Date.now() + draft.value.minutes * 60000 : draft.value?.endsAt))
const matchers = computed(() => draft.value?.matchers.filter((m) => m.label.trim() && m.value !== '') ?? [])
const affected = computed(() => (matchers.value.length ? al.active.value.filter((a) => matchLabels(matchers.value, a.labels)) : []))

const valid = computed(() => matchers.value.length && draft.value.comment.trim())
async function save() {
  if (!valid.value) return
  const next = {
    ...(props.silence ?? {}),
    matchers: matchers.value,
    startsAt: props.silence?.startsAt ?? Date.now(),
    endsAt: endsAt.value,
    comment: draft.value.comment.trim(),
  }
  if (await run(async () => void (await al.saveSilence(next)))) open.value = false
}
</script>

<template>
  <UiModal v-model:open="open" :width="620" :max-height="760" :label="t('alerts.silence.title')">
    <div v-if="draft" class="sedit">
      <header class="sedit__head">
        <h2><BellOff :size="18" />{{ silence ? t('alerts.silence.edit') : t('alerts.silence.create') }}</h2>
        <button type="button" class="sedit__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="sedit__body">
        <div class="k-field">
          <span>{{ t('alerts.silence.forLabels') }}</span>
          <MatchersEditor v-model="draft.matchers" :value-hints="al.valueHints.value" :empty-text="t('alerts.silence.emptyMatchers')" />
        </div>

        <div class="k-field">
          <span>{{ t('alerts.silence.howLong') }}</span>
          <UiSegmented v-model="draft.minutes" :options="[...(silence ? [{ value: null, label: t('alerts.silence.asWas') }] : []), ...DURATIONS]" size="sm" :label="t('alerts.silence.durationLabel')" />
          <small class="tnum">{{ t('alerts.silence.until', { time: stamp(endsAt) }) }}</small>
        </div>

        <label class="k-field">
          <span>{{ t('alerts.silence.reason') }}</span>
          <input v-model="draft.comment" class="k-input" :placeholder="t('alerts.silence.reasonPlaceholder')" />
        </label>

        <section class="sedit__affected">
          <h3>
            {{ t('alerts.silence.affected') }} <b class="tnum">{{ affected.length }}</b>
          </h3>
          <ul v-if="affected.length">
            <li v-for="a in affected.slice(0, 5)" :key="a.key">
              <span>{{ a.rule.name }}</span>
              <AlertLabels :labels="a.labels" :limit="3" />
            </li>
          </ul>
          <p v-else>{{ t('alerts.silence.noneAffected') }}</p>
        </section>
      </div>

      <footer class="sedit__foot">
        <p v-if="error" class="sedit__err" role="alert">{{ error }}</p>
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="!valid || busy" @click="save">{{ silence ? t('common.save') : t('alerts.silence.create') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.sedit {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.sedit__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.sedit__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.sedit__head h2 {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-size: 17px;
  font-weight: 500;
}

.sedit__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.sedit__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.sedit__body {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 20px 24px;
}

.sedit__affected {
  padding: 14px 16px;
  border-radius: 14px;
  background: var(--color-fog-white);
}

.sedit__affected h3 {
  font-size: 13px;
  font-weight: 400;
  color: var(--color-slate-gray);
}

.sedit__affected h3 b {
  font-weight: 500;
  color: var(--color-ink-black);
}

.sedit__affected ul {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 10px 0 0;
  padding: 0;
  list-style: none;
}

.sedit__affected li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  font-size: 13px;
}

.sedit__affected p {
  margin-top: 6px;
  font-size: 12.5px;
  color: var(--color-ash-gray);
}

.sedit__err {
  flex: 1;
  align-self: center;
  font-size: 12.5px;
  color: var(--status-crit);
}

.sedit__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}
</style>
