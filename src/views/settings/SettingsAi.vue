<script setup>
import { computed, reactive } from 'vue'
import { CircleAlert, CircleCheck, KeyRound, LoaderCircle, Sparkles, TriangleAlert } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { tr, useSettings } from '@/composables/useSettings'
import { MODELS, PROVIDERS, QUALITY, modelBy, providerById } from '@/data/llm'
import { num, timeAgo } from '@/lib/format'
import { t } from '@/i18n'

// Kazami AI: LLM provider keys, model choice, which data goes to the model, limits.
// A key is entered once: the hub stores it encrypted, the interface sees only its tail.
const st = useSettings()
const ai = st.state.ai

// ——— Keys ———
const drafts = reactive(Object.fromEntries(PROVIDERS.map((p) => [p.id, { key: '', editing: false, touched: false }])))
const slot = (id) => ai.providers[id]
const connected = (id) => !!slot(id).key && slot(id).status !== 'error'
const draftError = (id) => (drafts[id].touched ? st.keyError(id, drafts[id].key) : null)

function connect(id) {
  const d = drafts[id]
  d.touched = true
  if (st.keyError(id, d.key)) return
  if (id === 'local' && !/^https?:\/\/\S+$/.test(slot(id).baseUrl)) return
  st.setKey(id, d.key)
  Object.assign(d, { key: '', editing: false, touched: false })
  // The first connected model becomes the main one if there is none yet
  if (!ai.model) {
    const m = MODELS.find((x) => x.provider === id && x.quality === 'high') ?? MODELS.find((x) => x.provider === id)
    if (m) st.setModel('model', m.provider, m.id)
  }
  if (!ai.fastModel) {
    const f = MODELS.find((x) => x.provider === id && x.fast)
    if (f) st.setModel('fastModel', f.provider, f.id)
  }
}
const ago = (ms) => timeAgo(Math.round((Date.now() - ms) / 60000))

// ——— Models ———
// First the models of connected providers, the rest below and inactive
const models = computed(() => [...MODELS].sort((a, b) => connected(b.provider) - connected(a.provider)))
const current = computed(() => (ai.model ? modelBy(ai.model.provider, ai.model.id) : null))
const currentQuality = computed(() => (current.value ? QUALITY[current.value.quality] : null))
const pick = (m) => connected(m.provider) && st.setModel('model', m.provider, m.id)
const isCurrent = (m) => ai.model?.provider === m.provider && ai.model?.id === m.id
const fastOptions = computed(() =>
  MODELS.filter((m) => connected(m.provider)).map((m) => ({ value: `${m.provider}/${m.id}`, label: `${m.name} · ${providerById(m.provider).name}` })),
)
const fastValue = computed({
  get: () => (ai.fastModel ? `${ai.fastModel.provider}/${ai.fastModel.id}` : null),
  set: (v) => {
    const [provider, ...rest] = v.split('/')
    st.setModel('fastModel', provider, rest.join('/'))
  },
})
const fast = computed(() => (ai.fastModel ? modelBy(ai.fastModel.provider, ai.fastModel.id) : null))

// ——— Spend ———
const spent = computed(() => Math.min(1, ai.usage.monthUsd / Math.max(1, ai.limits.monthlyUsd)))
const anyConnected = computed(() => PROVIDERS.some((p) => connected(p.id)))
</script>

<template>
  <div class="spage">
    <!-- Quality warning: the main thing to know before choosing a model -->
    <aside class="ai-warn is-full" role="note">
      <TriangleAlert :size="20" class="ai-warn__icon" />
      <div>
        <h2>{{ t('settings.ai.warnTitle') }}</h2>
        <p>{{ t('settings.ai.warnText') }}</p>
        <p>{{ t('settings.ai.warnCheck') }}</p>
      </div>
    </aside>

    <SettingsSection class="is-full" title="Kazami AI" :description="t('settings.ai.description')">
      <template #actions>
        <UiSwitch v-model="ai.enabled">{{ ai.enabled ? t('settings.on') : t('settings.off') }}</UiSwitch>
      </template>
      <div v-if="ai.enabled" class="usage">
        <div class="usage__bar"><i :style="{ width: `${spent * 100}%` }" :class="{ 'is-warn': spent > 0.8 }" /></div>
        <i18n-t keypath="settings.ai.usage" tag="p" class="tnum">
          <template #spent><b>${{ num(ai.usage.monthUsd, 2) }}</b></template>
          <template #limit>${{ ai.limits.monthlyUsd }}</template>
          <template #requests>{{ t('settings.ai.requests', { n: num(ai.usage.requests, 0) }, ai.usage.requests) }}</template>
          <template #user>{{ ai.usage.topUser }}</template>
        </i18n-t>
      </div>
      <p v-else class="spage__muted">{{ t('settings.ai.disabledNote') }}</p>
    </SettingsSection>

    <template v-if="ai.enabled">
      <SettingsSection class="is-full" :title="t('settings.ai.providersTitle')" :description="t('settings.ai.providersDescription')">
        <div class="provs">
          <article v-for="p in PROVIDERS" :key="p.id" class="prov" :class="{ 'is-on': connected(p.id) }">
            <header class="prov__head">
              <div>
                <b>{{ p.name }}</b>
                <small>{{ p.hint }}</small>
              </div>
              <span v-if="slot(p.id).status === 'checking'" class="prov__state is-wait"><LoaderCircle :size="14" class="is-spin" />{{ t('settings.ai.checking') }}</span>
              <span v-else-if="slot(p.id).status === 'ok'" class="prov__state is-ok"><CircleCheck :size="14" />{{ t('settings.ai.connected') }}</span>
              <span v-else-if="slot(p.id).status === 'error'" class="prov__state is-err"><CircleAlert :size="14" />{{ t('settings.ai.error') }}</span>
              <span v-else class="prov__state">{{ t('settings.ai.notConnected') }}</span>
            </header>

            <!-- The key is already there -->
            <template v-if="slot(p.id).key && !drafts[p.id].editing">
              <p class="prov__key">
                <KeyRound :size="14" />
                <code>{{ slot(p.id).key.last4 ? `••••••••${slot(p.id).key.last4}` : t('settings.ai.noKey') }}</code>
                <small>{{ t('settings.ai.addedBy', { name: slot(p.id).key.by, ago: ago(slot(p.id).key.addedAt) }) }}</small>
              </p>
              <p v-if="p.baseUrl" class="prov__key"><code>{{ slot(p.id).baseUrl }}</code></p>
              <p v-if="slot(p.id).status === 'error'" class="spage__err">{{ tr(slot(p.id).error) }}</p>
              <p v-else-if="slot(p.id).checkedAt && slot(p.id).status === 'ok'" class="prov__checked">{{ t('settings.ai.checked', { ago: ago(slot(p.id).checkedAt) }) }}</p>
              <div class="prov__actions">
                <UiButton variant="ghost" size="sm" :disabled="slot(p.id).status === 'checking'" @click="st.checkKey(p.id)">{{ t('settings.check') }}</UiButton>
                <UiButton variant="quiet" size="sm" @click="drafts[p.id].editing = true">{{ t('settings.replace') }}</UiButton>
                <UiButton variant="quiet" size="sm" class="prov__del" @click="st.removeKey(p.id)">{{ t('common.delete') }}</UiButton>
              </div>
            </template>

            <!-- Connection -->
            <template v-else>
              <input v-if="p.baseUrl" v-model.trim="slot(p.id).baseUrl" class="k-input is-mono" placeholder="http://gpu-01:11434/v1" />
              <SecretInput v-model="drafts[p.id].key" :placeholder="p.keyPlaceholder" :invalid="!!draftError(p.id)" @enter="connect(p.id)" />
              <small v-if="draftError(p.id)" class="spage__err">{{ draftError(p.id) }}</small>
              <small v-else-if="p.baseUrl && drafts[p.id].touched && !/^https?:\/\/\S+$/.test(slot(p.id).baseUrl)" class="spage__err">{{ t('settings.ai.baseUrlError') }}</small>
              <div class="prov__actions">
                <UiButton variant="primary" size="sm" @click="connect(p.id)">{{ t('settings.ai.connect') }}</UiButton>
                <UiButton v-if="drafts[p.id].editing" variant="quiet" size="sm" @click="Object.assign(drafts[p.id], { editing: false, key: '', touched: false })">{{ t('common.cancel') }}</UiButton>
              </div>
            </template>
          </article>
        </div>
      </SettingsSection>

      <SettingsSection class="is-full" :title="t('settings.ai.modelTitle')" :description="t('settings.ai.modelDescription')">
        <p v-if="!anyConnected" class="spage__muted">{{ t('settings.ai.connectFirst') }}</p>

        <div class="models" role="radiogroup" :aria-label="t('settings.ai.mainModel')">
          <button
            v-for="m in models"
            :key="`${m.provider}/${m.id}`"
            type="button"
            role="radio"
            class="model"
            :class="{ 'is-current': isCurrent(m), 'is-off': !connected(m.provider) }"
            :aria-checked="isCurrent(m)"
            :disabled="!connected(m.provider)"
            :title="connected(m.provider) ? QUALITY[m.quality].text : t('settings.ai.needKey', { provider: providerById(m.provider).name })"
            @click="pick(m)"
          >
            <span class="model__radio" />
            <span class="model__text">
              <b>{{ m.name }} <Sparkles v-if="m.recommended" :size="13" class="model__rec" /></b>
              <small>{{ providerById(m.provider).name }} · {{ m.speed }} · {{ m.cost }}</small>
            </span>
            <UiBadge :tone="QUALITY[m.quality].tone">{{ QUALITY[m.quality].label }}</UiBadge>
          </button>
        </div>

        <div v-if="current" class="verdict" :class="`is-${current.quality}`">
          <component :is="current.quality === 'high' ? CircleCheck : TriangleAlert" :size="16" />
          <p>
            <b>{{ current.name }}</b> — {{ currentQuality.text[0].toLowerCase() + currentQuality.text.slice(1) }}
            <template v-if="current.quality === 'low'"> {{ t('settings.ai.lowNote') }}</template>
            <template v-else-if="current.quality === 'mid'"> {{ t('settings.ai.midNote') }}</template>
          </p>
        </div>
        <p v-else-if="anyConnected" class="spage__err">{{ t('settings.ai.noModel') }}</p>

        <div>
          <SettingRow :label="t('settings.ai.fastModel')" :hint="t('settings.ai.fastModelHint')">
            <UiSelect v-if="fastOptions.length" v-model="fastValue" :options="fastOptions" />
            <span v-else class="spage__muted">{{ t('settings.ai.noModels') }}</span>
          </SettingRow>
        </div>
        <p v-if="fast?.quality === 'low'" class="spage__muted">{{ t('settings.ai.fastLow', { name: fast.name }) }}</p>
      </SettingsSection>

      <SettingsSection :title="t('settings.ai.dataTitle')" :description="t('settings.ai.dataDescription')">
        <div>
          <SettingRow :label="t('settings.ai.logs')" :hint="t('settings.ai.logsHint')">
            <UiSwitch v-model="ai.data.sendLogs" />
          </SettingRow>
          <SettingRow :label="t('settings.ai.mask')" :hint="t('settings.ai.maskHint')">
            <UiSwitch v-model="ai.data.maskSecrets" />
          </SettingRow>
          <SettingRow :label="t('settings.ai.ips')" :hint="t('settings.ai.ipsHint')">
            <UiSwitch v-model="ai.data.sendIps" />
          </SettingRow>
        </div>
        <p v-if="ai.data.sendLogs && !ai.data.maskSecrets" class="verdict is-low">
          <TriangleAlert :size="16" />{{ t('settings.ai.unmasked') }}
        </p>
      </SettingsSection>

      <SettingsSection :title="t('settings.ai.limitsTitle')">
        <div>
          <SettingRow :label="t('settings.ai.budget')" :hint="t('settings.ai.budgetHint')">
            <span class="spage__inline">$<input v-model.number="ai.limits.monthlyUsd" class="k-input spage__num tnum" type="number" min="0" step="10" /></span>
          </SettingRow>
          <SettingRow :label="t('settings.ai.perUser')">
            <input v-model.number="ai.limits.perUserDaily" class="k-input spage__num tnum" type="number" min="1" step="10" />
          </SettingRow>
        </div>
      </SettingsSection>
    </template>
  </div>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.ai-warn {
  display: flex;
  gap: 14px;
  padding: 18px 22px;
  border-radius: var(--radius-card);
  color: #6b4513;
  background: color-mix(in srgb, var(--status-warn) 14%, var(--color-paper-white));
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--status-warn) 35%, transparent);
}

.ai-warn__icon {
  flex: none;
  margin-top: 1px;
  color: var(--status-warn);
}

.ai-warn h2 {
  font-size: 15px;
  font-weight: 500;
  color: #4d300a;
}

.ai-warn p {
  max-width: 760px;
  margin-top: 5px;
  font-size: 13px;
  line-height: 1.55;
}

/* ——— Spend ——— */
.usage {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.usage__bar {
  height: 6px;
  border-radius: 9999px;
  background: rgb(0 0 0 / 0.06);
  overflow: hidden;
}

.usage__bar i {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--color-ink-black);
  transition: width 0.4s var(--ease-out);
}

.usage__bar i.is-warn {
  background: var(--status-warn);
}

.usage p {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.usage b {
  font-weight: 500;
  color: var(--color-ink-black);
}

/* ——— Providers ——— */
.provs {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.prov {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
  padding: 16px;
  border-radius: 14px;
  background: var(--color-paper-white);
  transition: box-shadow 0.2s;
}

.prov.is-on {
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--status-ok) 40%, transparent);
}

.prov__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.prov__head > div {
  display: flex;
  flex-direction: column;
}

.prov__head b {
  font-size: 14px;
  font-weight: 500;
}

.prov__head small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.prov__state {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex: none;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.prov__state.is-ok {
  color: var(--status-ok);
}

.prov__state.is-err {
  color: var(--status-crit);
}

.prov__state.is-wait {
  color: var(--color-slate-gray);
}

.prov__key {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.prov__key code {
  color: var(--color-ink-black);
}

.prov__checked {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.prov .k-input {
  background: var(--surface-card-mist) !important;
}

.prov__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: auto;
}

.prov__del {
  color: var(--status-crit);
}

/* ——— Models ——— */
.models {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 8px;
}

.model {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 12px;
  text-align: left;
  background: var(--color-paper-white);
  transition: box-shadow 0.15s, opacity 0.2s;
}

.model:not(:disabled):hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.model.is-current {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black) !important;
}

.model.is-off {
  opacity: 0.45;
  cursor: not-allowed;
}

.model__radio {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  box-shadow: inset 0 0 0 1.5px var(--color-smoke-gray);
  transition: box-shadow 0.2s var(--ease-out);
}

.model.is-current .model__radio {
  box-shadow: inset 0 0 0 5px var(--color-ink-black);
}

.model__text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.model__text b {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13.5px;
  font-weight: 500;
}

.model__rec {
  color: var(--status-warn);
}

.model__text small {
  font-size: 12px;
  line-height: 1.35;
  color: var(--color-slate-gray);
}

.verdict {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 12px 14px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.5;
}

.verdict svg {
  flex: none;
  margin-top: 2px;
}

.verdict b {
  font-weight: 500;
}

.verdict.is-high {
  color: #24553a;
  background: color-mix(in srgb, var(--status-ok) 12%, transparent);
}

.verdict.is-mid {
  color: #6b4513;
  background: color-mix(in srgb, var(--status-warn) 14%, transparent);
}

.verdict.is-low {
  color: #7d2c1f;
  background: color-mix(in srgb, var(--status-crit) 12%, transparent);
}

.is-spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@container (max-width: 640px) {
  .provs {
    grid-template-columns: minmax(0, 1fr);
  }

  .ai-warn {
    padding: 16px;
  }
}
</style>
