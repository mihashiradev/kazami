<script setup>
import { computed, ref, watch } from 'vue'
import { Eye, EyeOff, Send, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import KazamiLogo from '@/components/brand/KazamiLogo.vue'
import { useAlerting } from '@backend/alerting'
import { CHANNEL_TYPES, channelType } from '@/lib/channels'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useAction } from '@/composables/useAction'
import { clock } from '@/lib/time'
import { duration, num } from '@/lib/format'
import { LOCALES, t } from '@/i18n'

// Notification channel: type, address and a check by sending a test message.
// On the right, how the message will look in the messenger.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ channel: { type: Object, default: null } })

const al = useAlerting()
const { busy, error, fields, run } = useAction()
const draft = ref(null)
const reveal = ref({})
const test = ref(null) // { status, error, at }
const testing = ref(false)
const confirmDelete = ref(false)

watch(open, (v) => {
  if (!v) return
  draft.value = props.channel
    ? JSON.parse(JSON.stringify(props.channel))
    : { type: 'telegram', name: '', config: {}, enabled: true, sendResolved: true, lang: al.defaultLang }
  draft.value.sendResolved ??= true
  draft.value.lang ??= al.defaultLang
  error.value = ''
  fields.value = {}
  confirmDelete.value = false
  reveal.value = {}
  test.value = null
}, { immediate: true })

const type = computed(() => channelType(draft.value?.type))
function pickType(type) {
  if (props.channel) return
  draft.value.type = type
  draft.value.config = {}
  test.value = null
}

/** The hub does not show the secret of a saved channel: an empty field means "keep the old one" */
const kept = (f) => f.secret && props.channel?.hasSecret
const filled = computed(() => type.value.fields.every((f) => !f.required || kept(f) || draft.value.config[f.key]?.trim()))
const valid = computed(() => draft.value?.name.trim() && filled.value)

async function sendTest() {
  testing.value = true
  const res = await al.testChannel(draft.value).catch((e) => ({ status: 'error', error: e.text ?? String(e) }))
  test.value = { ...res, at: Date.now() }
  testing.value = false
}

async function save() {
  if (!valid.value) return
  if (await run(async () => void (await al.saveChannel({ ...draft.value, name: draft.value.name.trim() })))) open.value = false
}
async function remove() {
  if (await run(async () => void (await al.removeChannel(props.channel.id)))) open.value = false
}
const otherError = computed(() => error.value && !type.value.fields.some((f) => fields.value[f.key]) && !fields.value.name)

// Sample message
const sample = {
  title: t('alerts.demo.rules.disk.name'),
  text: t('alerts.demo.rules.disk.summary', { mount: '/', host: 'db-01', value: `${num(93.4, 1)} %` }),
  labels: 'host=db-01 · project=prod · severity=critical',
}
</script>

<template>
  <UiModal v-model:open="open" :width="900" :max-height="780" :label="t('notifications.editor.title')">
    <div v-if="draft" class="cedit">
      <header class="cedit__head">
        <h2>{{ channel ? t('notifications.editor.title') : t('notifications.editor.newTitle') }}</h2>
        <button type="button" class="cedit__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="cedit__body">
        <div class="cedit__form">
          <div class="k-field">
            <span>{{ t('notifications.editor.where') }}</span>
            <div class="cedit__types">
              <button
                v-for="ct in CHANNEL_TYPES"
                :key="ct.type"
                type="button"
                :class="{ 'is-on': draft.type === ct.type }"
                :disabled="!!channel && draft.type !== ct.type"
                @click="pickType(ct.type)"
              >
                <i :style="{ background: ct.color }"><component :is="ct.icon" :size="15" /></i>
                {{ ct.label }}
              </button>
            </div>
          </div>

          <label class="k-field">
            <span>{{ t('notifications.editor.nameLabel') }}</span>
            <input v-model="draft.name" class="k-input" maxlength="80" :placeholder="t('notifications.editor.namePlaceholder', { type: type.label })" />
            <small v-if="fields.name" class="is-err">{{ fields.name }}</small>
          </label>

          <label v-for="f in type.fields" :key="f.key" class="k-field">
            <span>{{ f.label }}<template v-if="!f.required"> <small>— {{ t('notifications.optional') }}</small></template></span>
            <span class="cedit__secret">
              <input
                v-model="draft.config[f.key]"
                class="k-input is-mono"
                :type="f.secret && !reveal[f.key] ? 'password' : 'text'"
                :placeholder="kept(f) ? t('notifications.editor.keepSecret', { end: channel.secretLast4 || '••••' }) : f.placeholder"
                autocomplete="off"
                spellcheck="false"
              />
              <button v-if="f.secret" type="button" :title="reveal[f.key] ? t('notifications.editor.hide') : t('notifications.editor.show')" @click="reveal[f.key] = !reveal[f.key]">
                <component :is="reveal[f.key] ? EyeOff : Eye" :size="15" />
              </button>
            </span>
            <small v-if="fields[f.key]" class="is-err">{{ fields[f.key] }}</small>
          </label>

          <label class="k-field">
            <span>{{ t('notifications.editor.lang') }}</span>
            <UiSelect v-model="draft.lang" :options="LOCALES" />
          </label>

          <button type="button" class="k-switch" :aria-pressed="draft.sendResolved" @click="draft.sendResolved = !draft.sendResolved">
            <i />{{ t('notifications.editor.sendResolved') }}
          </button>
          <button type="button" class="k-switch" :aria-pressed="draft.enabled" @click="draft.enabled = !draft.enabled">
            <i />{{ draft.enabled ? t('notifications.editor.enabled') : t('notifications.editor.disabled') }}
          </button>
        </div>

        <aside class="cedit__preview">
          <h3>{{ t('notifications.editor.previewTitle') }}</h3>
          <div class="msg" :style="{ '--accent': type.color }">
            <div class="msg__from">
              <KazamiLogo class="msg__avatar" />
              <b>Kazami</b>
              <span class="tnum">{{ clock(Date.now()) }}</span>
            </div>
            <div class="msg__card">
              <p class="msg__title">{{ t('notifications.editor.msgFired', { title: sample.title }) }}</p>
              <p>{{ sample.text }}</p>
              <p class="msg__labels">{{ sample.labels }}</p>
              <p class="msg__links">{{ t('notifications.editor.msgLinks') }}</p>
            </div>
            <div v-if="draft.sendResolved" class="msg__card is-resolved">
              <p class="msg__title">{{ t('notifications.editor.msgResolved', { title: sample.title }) }}</p>
              <p>{{ t('notifications.editor.msgLasted', { d: duration(42) }) }}</p>
            </div>
          </div>

          <div class="cedit__test">
            <UiButton variant="ghost" size="sm" :disabled="!filled || testing" @click="sendTest">
              <Send />{{ testing ? t('notifications.editor.sending') : t('notifications.editor.sendTest') }}
            </UiButton>
            <p v-if="test?.status === 'ok'" class="is-ok">{{ t('notifications.editor.delivered', { time: clock(test.at), type: type.label }) }}</p>
            <p v-else-if="test" class="is-err">{{ test.error }}</p>
            <p v-else-if="!filled">{{ t('notifications.editor.fillRequired') }}</p>
          </div>
        </aside>
      </div>

      <footer class="cedit__foot">
        <UiButton v-if="channel && !confirmDelete" variant="quiet" class="cedit__delete" @click="confirmDelete = true">{{ t('notifications.editor.delete') }}</UiButton>
        <UiButton v-else-if="channel" variant="quiet" class="cedit__delete is-err" :disabled="busy" @click="remove">{{ t('notifications.editor.confirmDelete') }}</UiButton>
        <p v-if="otherError" class="cedit__refused is-err" role="alert">{{ error }}</p>
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="!valid || busy" @click="save">{{ channel ? t('common.save') : t('notifications.editor.add') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.cedit {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.cedit__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.cedit__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.cedit__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.cedit__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.cedit__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.cedit__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 360px;
}

.cedit__form {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 20px 24px 28px;
}

.cedit__types {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
}

.cedit__types button {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 40px;
  padding: 0 10px;
  border-radius: 10px;
  font-size: 13px;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s, background 0.15s;
}

.cedit__types button:hover:not(:disabled) {
  background: var(--active-bg);
}

.cedit__types button.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.cedit__types button:disabled {
  opacity: 0.35;
  cursor: default;
}

.cedit__types i {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 7px;
  color: #fff;
}

.cedit__secret {
  position: relative;
  display: block;
}

.cedit__secret button {
  position: absolute;
  top: 0;
  right: 0;
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  color: var(--color-ash-gray);
}

.cedit__secret button:hover {
  color: var(--color-ink-black);
}

.cedit__secret .k-input {
  padding-right: 36px;
}

.k-switch {
  align-self: flex-start;
}

.cedit__preview {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 20px;
  border-left: 1px solid var(--border-hairline);
  background: var(--color-fog-white);
}

.cedit__preview h3 {
  font-size: 13px;
  font-weight: 500;
}

.msg {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.msg__from {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
}

.msg__avatar {
  height: 22px;
  color: var(--color-ink-black);
}

.msg__from b {
  font-weight: 500;
}

.msg__from span {
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.msg__card {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border-left: 3px solid var(--status-crit);
  border-radius: 4px 12px 12px 4px;
  font-size: 12.5px;
  background: var(--color-paper-white);
  box-shadow: 0 1px 2px rgb(var(--tone) / 0.06);
}

.msg__card.is-resolved {
  border-left-color: var(--status-ok);
}

.msg__title {
  font-weight: 500;
}

.msg__labels {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11px;
  color: var(--color-slate-gray);
}

.msg__links {
  font-size: 12px;
  color: var(--accent);
}

.cedit__test {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  margin-top: auto;
  padding-top: 8px;
}

.cedit__test p {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.cedit__test .is-ok {
  color: var(--status-ok);
}

.cedit__test .is-err {
  color: var(--status-crit);
}

.cedit__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

.cedit__delete {
  margin-right: auto;
  color: var(--status-crit);
}

@media (max-width: 799.98px) {
  .cedit__body {
    grid-template-columns: minmax(0, 1fr);
  }

  .cedit__preview {
    border-left: 0;
    border-top: 1px solid var(--border-hairline);
  }

  .cedit__types {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
