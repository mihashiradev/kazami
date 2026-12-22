<script setup>
import { computed, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import MatchersEditor from '@/components/alerts/MatchersEditor.vue'
import ChannelBadge from './ChannelBadge.vue'
import { useAlerting } from '@backend/alerting'
import { useAction } from '@/composables/useAction'
import { REPEATS, WAITS, matchLabels, spanOptions } from '@/lib/alerting'
import { t } from '@/i18n'

// Route: which alerts (by labels) go to which channels, how to group them
// and how often to remind.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ route: { type: Object, default: null } })

const al = useAlerting()
const { busy, error, run } = useAction()
const draft = ref(null)
const isDefault = computed(() => props.route?.id === 'default')

watch(open, (v) => {
  if (!v) return
  error.value = ''
  al.loadHints()
  draft.value = props.route
    ? JSON.parse(JSON.stringify(props.route))
    : { name: '', matchers: [{ label: 'severity', op: '=', value: 'critical' }], channels: [], continue: false, groupBy: ['alertname'], wait: 30_000, repeat: 4 * 3_600_000, enabled: true }
}, { immediate: true })

const GROUP_KEYS = ['alertname', 'host', 'container', 'service', 'project', 'severity']

const toggle = (list, v) => {
  const i = list.indexOf(v)
  if (i >= 0) list.splice(i, 1)
  else list.push(v)
}
const affected = computed(() => {
  const ms = draft.value?.matchers.filter((m) => m.label.trim() && m.value !== '') ?? []
  return al.active.value.filter((a) => matchLabels(ms, a.labels)).length
})

// The default route may lead nowhere: then the remaining alerts are seen only in the interface
const valid = computed(() => isDefault.value || (draft.value?.name.trim() && draft.value?.channels.length))
async function save() {
  if (!valid.value) return
  const d = draft.value
  const next = { ...d, name: d.name.trim(), matchers: d.matchers.filter((m) => m.label.trim() && m.value !== '') }
  if (await run(async () => void (await al.saveRoute(next)))) open.value = false
}
</script>

<template>
  <UiModal v-model:open="open" :width="640" :max-height="800" :label="t('notifications.route.title')">
    <div v-if="draft" class="rtedit">
      <header class="rtedit__head">
        <h2>{{ isDefault ? t('notifications.route.defaultTitle') : route ? t('notifications.route.title') : t('notifications.route.newTitle') }}</h2>
        <button type="button" class="rtedit__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="rtedit__body">
        <p v-if="isDefault" class="rtedit__hint">{{ t('notifications.route.defaultHint') }}</p>
        <template v-else>
          <label class="k-field">
            <span>{{ t('notifications.route.name') }}</span>
            <input v-model="draft.name" class="k-input" :placeholder="t('notifications.route.namePlaceholder')" />
          </label>

          <div class="k-field">
            <span>{{ t('notifications.route.forLabels') }} <small>— {{ t('notifications.route.matchingNow', { n: affected }) }}</small></span>
            <MatchersEditor v-model="draft.matchers" :value-hints="al.valueHints.value" />
          </div>
        </template>

        <div class="k-field">
          <span>{{ t('notifications.route.sendTo') }}</span>
          <div class="rtedit__channels">
            <button
              v-for="c in al.state.channels"
              :key="c.id"
              type="button"
              :class="{ 'is-on': draft.channels.includes(c.id) }"
              :aria-pressed="draft.channels.includes(c.id)"
              @click="toggle(draft.channels, c.id)"
            >
              <ChannelBadge :channel="c" />
            </button>
            <small v-if="!al.state.channels.length" class="rtedit__hint">{{ t('notifications.route.noChannels') }}</small>
          </div>
        </div>

        <div class="k-field">
          <span>{{ t('notifications.route.groupBy') }}</span>
          <div class="rtedit__keys">
            <button v-for="k in GROUP_KEYS" :key="k" type="button" class="k-chip" :class="{ 'is-on': draft.groupBy.includes(k) }" @click="toggle(draft.groupBy, k)">{{ k }}</button>
          </div>
        </div>

        <div class="rtedit__grid">
          <label class="k-field">
            <span>{{ t('notifications.route.wait') }}</span>
            <UiSelect v-model="draft.wait" :options="spanOptions(WAITS, draft.wait)" />
          </label>
          <label class="k-field">
            <span>{{ t('notifications.route.repeat') }}</span>
            <UiSelect v-model="draft.repeat" :options="spanOptions(REPEATS, draft.repeat)" />
          </label>
        </div>

        <template v-if="!isDefault">
          <button type="button" class="k-switch" :aria-pressed="draft.continue" @click="draft.continue = !draft.continue">
            <i />{{ t('notifications.route.continue') }}
          </button>
          <small class="rtedit__hint">
            {{ draft.continue ? t('notifications.route.continueOn') : t('notifications.route.continueOff') }}
          </small>
        </template>
      </div>

      <footer class="rtedit__foot">
        <p v-if="error" class="rtedit__err" role="alert">{{ error }}</p>
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="!valid || busy" @click="save">{{ route ? t('common.save') : t('notifications.route.add') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.rtedit {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.rtedit__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.rtedit__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.rtedit__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.rtedit__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.rtedit__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.rtedit__body {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 20px 24px 24px;
}

.rtedit__hint {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

small.rtedit__hint {
  margin-top: -10px;
}

.rtedit__channels {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
}

.rtedit__channels button {
  display: flex;
  align-items: center;
  min-width: 0;
  height: 40px;
  padding: 0 10px;
  border-radius: 10px;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s;
}

.rtedit__channels button.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.rtedit__keys {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.rtedit__keys .k-chip {
  height: 26px;
  padding: 0 10px;
  cursor: pointer;
}

.rtedit__keys .k-chip.is-on {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
}

.rtedit__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.k-switch {
  align-self: flex-start;
}

.rtedit__err {
  flex: 1;
  align-self: center;
  font-size: 12.5px;
  color: var(--status-crit);
}

.rtedit__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}
</style>
