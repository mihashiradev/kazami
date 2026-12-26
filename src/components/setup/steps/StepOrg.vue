<script setup>
import { onMounted, ref } from 'vue'
import SetupField from '@/components/setup/SetupField.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useSetup } from '@/composables/useSetup'
import { INSTANCE } from '@/data/instance'
import { slugify } from '@/lib/slug'
import { tzOptions } from '@/lib/timezones'
import { t } from '@/i18n'

// Organization: name, short name, time zone, time format and whether traces are needed
const setup = useSetup()
const { draft, err } = setup
const org = draft.org

const timeOptions = [
  { value: '24', label: '14:30' },
  { value: '12', label: '2:30 PM' },
]
function onSlug(e) {
  org.slugEdited = true
  org.slug = slugify(e.target.value)
  e.target.value = org.slug
}

const nameInput = ref(null)
onMounted(() => nameInput.value?.focus())
</script>

<template>
  <section class="su-step">
    <header class="su-head">
      <h1>{{ t('setup.org.title') }}</h1>
      <p class="su-lead">{{ t('setup.org.lead') }}</p>
    </header>

    <div class="su-grid">
      <SetupField :label="t('setup.org.name')" :error="err('name')" wide>
        <input
          ref="nameInput"
          :value="org.name"
          class="k-input su-big"
          maxlength="60"
          :placeholder="t('setup.org.namePh')"
          autocomplete="organization"
          @input="setup.setName($event.target.value)"
          @keydown.enter="setup.next()"
        />
      </SetupField>
      <SetupField :label="t('setup.org.slug')" :error="err('slug')" :hint="t('setup.org.slugHint')" wide>
        <span class="slug">
          <span class="slug__base">{{ INSTANCE.publicUrl.replace(/^https?:\/\//, '') }}/</span>
          <input :value="org.slug" class="k-input is-mono" maxlength="40" spellcheck="false" placeholder="acme" @input="onSlug" @keydown.enter="setup.next()" />
        </span>
      </SetupField>
      <SetupField :label="t('setup.org.timezone')" :hint="t('setup.org.timezoneHint')" tag="div">
        <UiSelect v-model="org.timezone" :options="tzOptions()" />
      </SetupField>
      <SetupField :label="t('setup.org.timeFormat')" tag="div">
        <UiSegmented v-model="org.timeFormat" :options="timeOptions" size="sm" :label="t('setup.org.timeFormat')" />
      </SetupField>
      <SetupField :label="t('setup.org.traces')" :hint="t('setup.org.tracesHint')" tag="div" wide>
        <UiSwitch v-model="draft.traces">{{ t('setup.org.tracesOn') }}</UiSwitch>
      </SetupField>
    </div>
  </section>
</template>

<style scoped>
.slug {
  display: flex;
  align-items: center;
  border-radius: 10px;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s;
}

.slug:focus-within {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.slug__base {
  flex: none;
  max-width: 55%;
  overflow: hidden;
  padding-left: 12px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-ash-gray);
}

.slug .k-input {
  padding-left: 1px;
  background: transparent;
  box-shadow: none !important;
}

.sfield.is-error .slug {
  box-shadow: inset 0 0 0 1.5px var(--status-crit);
}
</style>
