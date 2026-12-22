<script setup>
import { computed } from 'vue'
import { BellRing, DatabaseBackup } from 'lucide-vue-next'
import SetupField from '@/components/setup/SetupField.vue'
import SetupTest from '@/components/setup/SetupTest.vue'
import SetupToggle from '@/components/setup/SetupToggle.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useSetup } from '@/composables/useSetup'
import { AWS_REGIONS, COMPAT_PRESETS, PROVIDERS, compatPreset, urlOf } from '@/data/s3'
import { t } from '@/i18n'

// Data: retention periods and hub backups to S3 (Amazon S3, Cloudflare R2, S3-compatible)
const setup = useSetup()
const { draft, secrets, err } = setup
const d = draft.data
const s = d.storage

const SIGNALS = [
  { key: 'metrics', label: t('settings.data.metrics'), hint: t('settings.data.metricsHint'), options: [7, 14, 30, 90, 180, 365] },
  { key: 'logs', label: t('settings.data.logs'), hint: t('settings.data.logsHint'), options: [3, 7, 14, 30, 90] },
]
const optionsOf = (sig) => sig.options.map((n) => ({ value: n, label: t('settings.daysShort', { n }) }))

const providerOptions = PROVIDERS.map((p) => ({ value: p.id, label: p.name }))
const provider = computed(() => PROVIDERS.find((p) => p.id === s.provider))
const c = computed(() => s[s.provider])

const presetOptions = COMPAT_PRESETS.map((p) => ({ value: p.id, label: p.name }))
const preset = computed({
  get: () => s.s3.preset,
  set(id) {
    const p = compatPreset(id)
    Object.assign(s.s3, { preset: p.id, endpoint: p.endpoint, region: p.region, pathStyle: p.pathStyle })
  },
})
const PLACEHOLDER = { aws: 'AKIA…', s3: 'access key' }
const keyPh = computed(() => (s.provider === 'r2' ? t('settings.storage.r2KeyIdPlaceholder') : PLACEHOLDER[s.provider]))
</script>

<template>
  <section class="su-step">
    <header class="su-head">
      <h1>{{ t('setup.data.title') }}</h1>
      <p class="su-lead">{{ t('setup.data.lead') }}</p>
    </header>

    <div class="su-card">
      <h2>{{ t('setup.data.retention') }}</h2>
      <div class="ret">
        <div v-for="sig in SIGNALS" :key="sig.key" class="ret__row">
          <span class="ret__text">
            <b>{{ sig.label }}</b>
            <small>{{ sig.hint }}</small>
          </span>
          <UiSegmented v-model="d.retention[sig.key]" :options="optionsOf(sig)" size="sm" :label="t('settings.data.retentionAria', { signal: sig.label })" />
        </div>
      </div>
      <p class="su-muted">{{ t('setup.data.retentionHint') }}</p>
    </div>

    <SetupToggle v-model="d.starters" :icon="BellRing" :title="t('setup.data.starters')" :text="t('setup.data.startersText')" />
    <SetupToggle v-model="d.backups" :icon="DatabaseBackup" :title="t('setup.data.backups')" :text="t('setup.data.backupsText')" />

    <UiAutoHeight>
      <Transition name="su-reveal">
        <div v-if="d.backups" class="su-card">
          <SetupField :label="t('setup.data.provider')" tag="div" :hint="provider.hint">
            <UiSegmented v-model="s.provider" :options="providerOptions" size="sm" :label="t('setup.data.provider')" />
          </SetupField>

          <Transition name="su-swap" mode="out-in">
            <div :key="s.provider" class="su-grid">
              <template v-if="s.provider === 'aws'">
                <SetupField :label="t('settings.storage.region')" tag="div">
                  <UiSelect v-model="s.aws.region" :options="AWS_REGIONS" />
                </SetupField>
              </template>
              <template v-else-if="s.provider === 'r2'">
                <SetupField label="Account ID" :error="err('accountId')">
                  <input v-model.trim="s.r2.accountId" class="k-input is-mono" :placeholder="t('settings.storage.accountIdPlaceholder')" spellcheck="false" autocomplete="off" />
                </SetupField>
              </template>
              <template v-else>
                <SetupField :label="t('setup.data.service')" tag="div">
                  <UiSelect v-model="preset" :options="presetOptions" />
                </SetupField>
                <SetupField label="Endpoint" :error="err('endpoint')">
                  <input v-model.trim="s.s3.endpoint" class="k-input is-mono" spellcheck="false" autocomplete="off" />
                </SetupField>
              </template>

              <SetupField :label="t('settings.storage.bucket')" :error="err('bucket')">
                <input v-model.trim="c.bucket" class="k-input is-mono" spellcheck="false" autocomplete="off" />
              </SetupField>
              <SetupField label="Access Key ID" :error="err('accessKeyId')">
                <input v-model.trim="c.accessKeyId" class="k-input is-mono" :placeholder="keyPh" spellcheck="false" autocomplete="off" />
              </SetupField>
              <SetupField label="Secret Access Key" :error="err('secret')">
                <SecretInput v-model="secrets.s3Secret" :invalid="!!err('secret')" />
              </SetupField>

              <SetupTest
                :result="d.test"
                :label="t('setup.data.test')"
                :running="t('setup.data.testing')"
                :ok="t('setup.data.testOk', { url: urlOf(s) })"
                :hint="urlOf(s)"
                @test="setup.test()"
              />
            </div>
          </Transition>
        </div>
      </Transition>
    </UiAutoHeight>
  </section>
</template>

<style scoped>
.ret {
  display: flex;
  flex-direction: column;
}

.ret__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 20px;
  padding: 12px 0;
  border-top: 1px solid var(--border-hairline);
}

.ret__row:first-child {
  border-top: 0;
  padding-top: 0;
}

.ret__text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 180px;
}

.ret__text b {
  font-size: 14px;
  font-weight: 500;
}

.ret__text small {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}
</style>
