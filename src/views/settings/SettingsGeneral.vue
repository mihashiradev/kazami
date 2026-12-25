<script setup>
import { computed } from 'vue'
import { ArrowRight, Check } from 'lucide-vue-next'
import { pages } from '@backend/pages'
import OverviewMode from '@/components/settings/OverviewMode.vue'
import WorkloadsMode from '@/components/settings/WorkloadsMode.vue'
import { useOrgSettings } from '@backend/settings'
import GeneralHub from '@/components/settings/GeneralHub.vue'
import GeneralMail from '@/components/settings/GeneralMail.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useLoad } from '@/composables/useAction'
import { useAuth } from '@/composables/useAuth'
import { ENV, INSTANCE } from '@/data/instance'
import { vColumns } from '@/lib/columns'
import { LOCALES, locale, t } from '@/i18n'
import { tzOptions } from '@/lib/timezones'

// General: organization name and email, time, interface language
const { form, slug, errors, error, canEdit, load } = useOrgSettings()
const { ready, failed } = useLoad(load)
const auth = useAuth()

const zones = computed(() => tzOptions(form.timezone))
const weekOptions = [
  { value: 1, label: t('settings.general.monday') },
  { value: 0, label: t('settings.general.sunday') },
]
const timeOptions = [
  { value: '24', label: '14:30' },
  { value: '12', label: '2:30 PM' },
]
// Show a refusal at the field; if there is no field, on a line at the top
const topError = computed(() => (errors.value.name || errors.value.contactEmail ? '' : error.value))

const LINKS = [
  { to: '/notifications', page: 'notifications', label: t('settings.general.linkNotifications') },
  { to: '/projects', page: 'projects', label: t('settings.general.linkProjects') },
  { to: '/settings/sources?tab=tokens', page: 'sources', label: t('settings.general.linkTokens') },
].filter((l) => pages[l.page])
</script>

<template>
  <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
  <div v-else-if="ready" v-columns="1240" class="spage">
    <p v-if="topError" class="spage__err is-full" role="alert">{{ topError }}</p>
    <SettingsSection :title="t('settings.general.orgTitle')" :description="t('settings.general.orgDescription')">
      <div>
        <SettingRow :label="t('settings.general.name')" wide>
          <input v-model="form.name" class="k-input spage__field" maxlength="60" :disabled="!canEdit" />
          <small v-if="errors.name" class="spage__err">{{ errors.name }}</small>
        </SettingRow>
        <SettingRow :label="t('settings.general.slug')" :hint="t('settings.general.slugHint')" wide>
          <span class="spage__inline"><code>{{ slug }}</code><UiCopyButton :text="slug" compact /></span>
        </SettingRow>
        <SettingRow :label="t('settings.general.publicUrl')" :hint="t('settings.general.publicUrlEnv', { env: ENV.url })" wide>
          <span class="spage__inline"><code>{{ INSTANCE.publicUrl }}</code><UiCopyButton :text="INSTANCE.publicUrl" compact /></span>
        </SettingRow>
        <SettingRow :label="t('settings.general.email')" :hint="t('settings.general.emailHint')" wide>
          <input v-model.trim="form.contactEmail" class="k-input spage__field" type="email" :disabled="!canEdit" />
          <small v-if="errors.contactEmail" class="spage__err">{{ errors.contactEmail }}</small>
        </SettingRow>
      </div>
    </SettingsSection>

    <GeneralMail v-if="auth.allowed('org')" />

    <SettingsSection :title="t('lang.title')" :description="t('lang.description')">
      <div class="modes" role="radiogroup" :aria-label="t('lang.title')">
        <button
          v-for="l in LOCALES"
          :key="l.value"
          type="button"
          role="radio"
          class="mode"
          :class="{ 'is-on': locale === l.value }"
          :aria-checked="locale === l.value"
          :lang="l.value"
          :title="locale === l.value ? '' : t('lang.reload')"
          @click="auth.setLanguage(l.value)"
        >
          <span class="mode__check"><Check v-if="locale === l.value" :size="12" :stroke-width="2.6" /></span>
          <b>{{ l.label }}</b>
          <small>{{ t(`lang.${l.value}`) === l.label ? l.tag : t(`lang.${l.value}`) }}</small>
        </button>
      </div>
    </SettingsSection>

    <fieldset class="plain" :disabled="!canEdit">
      <SettingsSection :title="t('settings.general.timeTitle')" :description="t('settings.general.timeDescription')">
        <div>
          <SettingRow :label="t('settings.general.timezone')" :hint="t('settings.general.timezoneHint')">
            <UiSelect v-model="form.timezone" :options="zones" />
          </SettingRow>
          <SettingRow :label="t('settings.general.weekStart')">
            <UiSegmented v-model="form.weekStart" :options="weekOptions" size="sm" :label="t('settings.general.weekStartAria')" />
          </SettingRow>
          <SettingRow :label="t('settings.general.timeFormat')">
            <UiSegmented v-model="form.timeFormat" :options="timeOptions" size="sm" :label="t('settings.general.timeFormat')" />
          </SettingRow>
        </div>
      </SettingsSection>
    </fieldset>

    <!-- Demo only for now: the hub does not count services yet -->
    <WorkloadsMode v-if="form.workloads" v-model="form.workloads" :disabled="!canEdit" />
    <OverviewMode />
    <GeneralHub />

    <div v-if="LINKS.length" class="more is-full">
      <RouterLink v-for="l in LINKS" :key="l.to" :to="l.to" class="more__link">{{ l.label }} <ArrowRight :size="14" /></RouterLink>
    </div>
  </div>
</template>

<style scoped src="./page.css"></style>
<style scoped src="../../components/settings/general.css"></style>
