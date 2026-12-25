<script setup>
import { computed, reactive } from 'vue'
import { CircleAlert, CircleCheck, KeyRound, LoaderCircle, Sparkles, TriangleAlert } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCardGrid from '@/components/ui/UiCardGrid.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAiSettings } from '@backend/ai'
import { useAction, useLoad } from '@/composables/useAction'
import { PROVIDERS, QUALITY, keyError, providerById } from '@/data/llm'
import { agoText, num } from '@/lib/format'
import { vColumns } from '@/lib/columns'
import { t } from '@/i18n'

// Kazami AI: LLM provider keys, model choice, which data goes to the model, limits.
// A key is entered once: the hub stores it encrypted, the interface sees only its tail.
const { form, info, errors, error, canEdit, load, connect: send, check, disconnect, setModel } = useAiSettings()
const { ready, failed } = useLoad(load)

// ——— Keys ———
const cards = reactive(
  Object.fromEntries(PROVIDERS.map((p) => [p.id, { key: '', baseUrl: '', editing: false, touched: false, sure: false, round: 0, ...useAction() }])),
)
const slot = (id) => info.providers[id]
const works = (id) => !!slot(id)?.ok
const badUrl = (id) => id === 'local' && !/^https?:\/\/\S+$/.test(cards[id].baseUrl) && t('settings.ai.baseUrlError')
const draftErrors = (id) => ({
  key: cards[id].fields.key || (cards[id].touched && keyError(id, cards[id].key)) || '',
  baseUrl: cards[id].fields.baseUrl || (cards[id].touched && badUrl(id)) || '',
})

function edit(id) {
  Object.assign(cards[id], { editing: true, baseUrl: slot(id).baseUrl })
}
function close(id) {
  Object.assign(cards[id], { key: '', editing: false, touched: false })
  cards[id].round++
  cards[id].clear()
}
async function connect(id) {
  const c = cards[id]
  c.touched = true
  if (keyError(id, c.key) || badUrl(id)) return
  if (await c.run(() => send(id, { baseUrl: c.baseUrl, key: c.key.trim() }))) close(id)
}
function remove(id) {
  const c = cards[id]
  c.sure = !c.sure
  if (!c.sure) c.run(() => disconnect(id))
}

// ——— Models ———
// First the models of connected providers, the rest below and inactive
const models = computed(() => info.models.toSorted((a, b) => works(b.provider) - works(a.provider)))
const known = (ref) => ref && (info.models.find((m) => m.provider === ref.provider && m.id === ref.id) ?? { ...ref, name: ref.id })
const current = computed(() => known(info.model))
const fast = computed(() => known(info.fastModel))
const picking = reactive(useAction())
const pick = (kind, provider, id) => picking.run(() => setModel(kind, provider, id))
const isCurrent = (m) => info.model?.provider === m.provider && info.model?.id === m.id
const fastOptions = computed(() =>
  info.models.filter((m) => works(m.provider)).map((m) => ({ value: `${m.provider}/${m.id}`, label: `${m.name} · ${providerById(m.provider).name}` })),
)
const fastValue = computed({
  get: () => (info.fastModel ? `${info.fastModel.provider}/${info.fastModel.id}` : null),
  set: (v) => {
    const [provider, ...rest] = v.split('/')
    pick('fastModel', provider, rest.join('/'))
  },
})
const anyConnected = computed(() => PROVIDERS.some((p) => works(p.id)))
const noLocal = computed(() => works('local') && !info.models.some((m) => m.provider === 'local'))

// ——— Spend ———
const spent = computed(() => Math.min(1, info.usage.monthUsd / Math.max(1, form.monthlyUsd || 0)))
</script>

<template>
  <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
  <div v-else-if="ready" v-columns="1240" class="spage">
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
        <UiSwitch v-model="form.enabled" :disabled="!canEdit">{{ form.enabled ? t('settings.on') : t('settings.off') }}</UiSwitch>
      </template>
      <div v-if="form.enabled" class="usage">
        <div class="usage__bar"><i :style="{ width: `${spent * 100}%` }" :class="{ 'is-warn': spent > 0.8 }" /></div>
        <p class="tnum">
          <i18n-t keypath="settings.ai.usage" tag="span">
            <template #spent><b>${{ num(info.usage.monthUsd, 2) }}</b></template>
            <template #limit>${{ form.monthlyUsd }}</template>
            <template #requests>{{ t('settings.ai.requests', { n: num(info.usage.requests, 0) }, info.usage.requests) }}</template>
          </i18n-t>
          <template v-if="info.usage.topUser"> · {{ t('settings.ai.topUser', { user: info.usage.topUser }) }}</template>
        </p>
      </div>
      <p v-else class="spage__muted">{{ t('settings.ai.disabledNote') }}</p>
      <p v-if="error" class="spage__err" role="alert">{{ error }}</p>
    </SettingsSection>

    <template v-if="form.enabled">
      <SettingsSection class="is-full" :title="t('settings.ai.providersTitle')" :description="t('settings.ai.providersDescription')">
        <div class="provs">
          <article v-for="p in PROVIDERS" :key="p.id" class="prov" :class="{ 'is-on': works(p.id) }">
            <header class="prov__head">
              <div>
                <b>{{ p.name }}</b>
                <small>{{ p.hint }}</small>
              </div>
              <span v-if="cards[p.id].busy" class="prov__state is-wait"><LoaderCircle :size="14" class="is-spin" />{{ t('settings.ai.checking') }}</span>
              <span v-else-if="works(p.id)" class="prov__state is-ok"><CircleCheck :size="14" />{{ t('settings.ai.connected') }}</span>
              <span v-else-if="slot(p.id)" class="prov__state is-err"><CircleAlert :size="14" />{{ t('settings.ai.error') }}</span>
              <span v-else class="prov__state">{{ t('settings.ai.notConnected') }}</span>
            </header>

            <!-- Already connected -->
            <template v-if="slot(p.id) && !cards[p.id].editing">
              <p class="prov__key">
                <KeyRound :size="14" />
                <code>{{ slot(p.id).last4 ? `••••••••${slot(p.id).last4}` : t('settings.ai.noKey') }}</code>
                <small v-if="slot(p.id).by">{{ t('settings.ai.addedBy', { name: slot(p.id).by, ago: agoText(slot(p.id).addedAt) }) }}</small>
              </p>
              <p v-if="slot(p.id).baseUrl" class="prov__key"><code>{{ slot(p.id).baseUrl }}</code></p>
              <p v-if="cards[p.id].error || slot(p.id).error" class="spage__err" role="alert">{{ cards[p.id].error || slot(p.id).error }}</p>
              <p v-else-if="slot(p.id).checkedAt" class="prov__checked">{{ t('settings.ai.checked', { ago: agoText(slot(p.id).checkedAt) }) }}</p>
              <div v-if="canEdit" class="prov__actions" @mouseleave="cards[p.id].sure = false">
                <UiButton variant="ghost" size="sm" :disabled="cards[p.id].busy" @click="cards[p.id].run(() => check(p.id))">{{ t('settings.check') }}</UiButton>
                <UiButton variant="quiet" size="sm" :disabled="cards[p.id].busy" @click="edit(p.id)">{{ t('settings.replace') }}</UiButton>
                <UiButton variant="quiet" size="sm" class="prov__del" :disabled="cards[p.id].busy" @click="remove(p.id)">
                  {{ cards[p.id].sure ? t('ai.view.sure') : t('common.delete') }}
                </UiButton>
              </div>
            </template>

            <!-- Connection -->
            <form v-else-if="canEdit" class="prov__form" @submit.prevent="connect(p.id)">
              <input
                v-if="p.baseUrl"
                v-model.trim="cards[p.id].baseUrl"
                class="k-input is-mono"
                placeholder="http://gpu-01:11434/v1"
                :aria-label="t('settings.ai.baseUrl')"
                spellcheck="false"
                autocomplete="off"
              />
              <small v-if="draftErrors(p.id).baseUrl" class="spage__err">{{ draftErrors(p.id).baseUrl }}</small>
              <SecretInput :key="cards[p.id].round" v-model="cards[p.id].key" :placeholder="p.keyPlaceholder" :invalid="!!draftErrors(p.id).key" />
              <small v-if="draftErrors(p.id).key" class="spage__err">{{ draftErrors(p.id).key }}</small>
              <small v-else-if="p.id === 'local' && slot(p.id)?.last4" class="prov__checked">{{ t('settings.ai.keyKept') }}</small>
              <p v-if="cards[p.id].error && !Object.keys(cards[p.id].fields).length" class="spage__err" role="alert">{{ cards[p.id].error }}</p>
              <div class="prov__actions">
                <UiButton type="submit" variant="primary" size="sm" :disabled="cards[p.id].busy">{{ t('settings.ai.connect') }}</UiButton>
                <UiButton v-if="cards[p.id].editing" variant="quiet" size="sm" @click="close(p.id)">{{ t('common.cancel') }}</UiButton>
              </div>
            </form>
          </article>
        </div>
      </SettingsSection>

      <SettingsSection class="is-full" :title="t('settings.ai.modelTitle')" :description="t('settings.ai.modelDescription')">
        <p v-if="!anyConnected" class="spage__muted">{{ t('settings.ai.connectFirst') }}</p>
        <p v-if="noLocal" class="spage__err">{{ t('settings.ai.localEmpty') }}</p>

        <UiCardGrid :count="models.length" :min="260" :max="2" :gap="8" role="radiogroup" :aria-label="t('settings.ai.mainModel')">
          <button
            v-for="m in models"
            :key="`${m.provider}/${m.id}`"
            type="button"
            role="radio"
            class="model"
            :class="{ 'is-current': isCurrent(m), 'is-off': !works(m.provider) }"
            :aria-checked="isCurrent(m)"
            :disabled="!canEdit || !works(m.provider)"
            :title="works(m.provider) ? QUALITY[m.quality].text : t('settings.ai.needKey', { provider: providerById(m.provider).name })"
            @click="pick('model', m.provider, m.id)"
          >
            <span class="model__radio" />
            <span class="model__text">
              <b>{{ m.name }} <Sparkles v-if="m.recommended" :size="13" class="model__rec" /></b>
              <small>{{ providerById(m.provider).name }} · {{ m.speed }} · {{ m.cost }}</small>
            </span>
            <UiBadge :tone="QUALITY[m.quality].tone">{{ QUALITY[m.quality].label }}</UiBadge>
          </button>
        </UiCardGrid>
        <p v-if="picking.error" class="spage__err" role="alert">{{ picking.error }}</p>

        <div v-if="current?.quality" class="verdict" :class="`is-${current.quality}`">
          <component :is="current.quality === 'high' ? CircleCheck : TriangleAlert" :size="16" />
          <p>
            <b>{{ current.name }}</b> — {{ QUALITY[current.quality].text[0].toLowerCase() + QUALITY[current.quality].text.slice(1) }}
            <template v-if="current.quality === 'low'"> {{ t('settings.ai.lowNote') }}</template>
            <template v-else-if="current.quality === 'mid'"> {{ t('settings.ai.midNote') }}</template>
          </p>
        </div>
        <p v-else-if="anyConnected && !current" class="spage__err">{{ t('settings.ai.noModel') }}</p>

        <div>
          <SettingRow :label="t('settings.ai.fastModel')" :hint="t('settings.ai.fastModelHint')">
            <UiSelect v-if="fastOptions.length" v-model="fastValue" :options="fastOptions" :disabled="!canEdit" />
            <span v-else class="spage__muted">{{ t('settings.ai.noModels') }}</span>
          </SettingRow>
        </div>
        <p v-if="fast?.quality === 'low'" class="spage__muted">{{ t('settings.ai.fastLow', { name: fast.name }) }}</p>
      </SettingsSection>

    </template>

    <!-- Applies to MCP assistants too, so it is visible even when Kazami AI is off -->
    <SettingsSection :class="{ 'is-full': !form.enabled }" :title="t('settings.ai.dataTitle')" :description="t('settings.ai.dataDescription')">
      <div>
        <SettingRow :label="t('settings.ai.logs')" :hint="t('settings.ai.logsHint')">
          <UiSwitch v-model="form.sendLogs" :disabled="!canEdit" />
        </SettingRow>
        <SettingRow :label="t('settings.ai.mask')" :hint="t('settings.ai.maskHint')">
          <UiSwitch v-model="form.maskSecrets" :disabled="!canEdit" />
        </SettingRow>
        <SettingRow :label="t('settings.ai.ips')" :hint="t('settings.ai.ipsHint')">
          <UiSwitch v-model="form.sendIps" :disabled="!canEdit" />
        </SettingRow>
      </div>
      <p v-if="form.sendLogs && !form.maskSecrets" class="verdict is-low">
        <TriangleAlert :size="16" />{{ t('settings.ai.unmasked') }}
      </p>
    </SettingsSection>

    <SettingsSection v-if="form.enabled" :title="t('settings.ai.limitsTitle')">
      <div>
        <SettingRow :label="t('settings.ai.budget')" :hint="t('settings.ai.budgetHint')">
          <span class="spage__inline">$<input v-model.number="form.monthlyUsd" class="k-input spage__num tnum" type="number" min="0" step="10" :disabled="!canEdit" /></span>
        </SettingRow>
        <p v-if="errors.monthlyUsd" class="spage__err">{{ errors.monthlyUsd }}</p>
        <SettingRow :label="t('settings.ai.perUser')" :hint="t('settings.ai.perUserHint')">
          <input v-model.number="form.perUserDaily" class="k-input spage__num tnum" type="number" min="1" step="10" :disabled="!canEdit" />
        </SettingRow>
        <p v-if="errors.perUserDaily" class="spage__err">{{ errors.perUserDaily }}</p>
      </div>
    </SettingsSection>
  </div>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.ai-warn {
  display: flex;
  gap: 14px;
  padding: 18px 22px;
  border-radius: var(--radius-card);
  color: var(--warn-deep);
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
  color: var(--warn-deep);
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
  background: rgb(var(--tone) / 0.06);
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

.prov__form {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 10px;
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
  color: var(--green-ink);
  background: color-mix(in srgb, var(--status-ok) 12%, transparent);
}

.verdict.is-mid {
  color: var(--warn-deep);
  background: color-mix(in srgb, var(--status-warn) 14%, transparent);
}

.verdict.is-low {
  color: var(--crit-deep);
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
