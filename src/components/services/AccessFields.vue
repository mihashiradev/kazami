<script setup>
import { ref } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { TYPES } from '@/lib/types'
import { t } from '@/i18n'

// Where the agent finds the program and as whom it reads statistics. The form comes from emptyAccess or accessOf.
// The address is usually enough, the rest is collapsed
const form = defineModel('form', { type: Object, required: true })
defineProps({
  fields: { type: Object, default: () => ({}) }, // hub refusals by field
  saved: { type: Boolean, default: false }, // the password is already on the hub
  expand: { type: Boolean, default: false },
})
const open = ref(false)
</script>

<template>
  <div class="af">
    <div class="af__row">
      <label v-if="form.box" class="k-field af__port">
        <span>{{ t('services.connect.port', { type: TYPES[form.type].label }) }}</span>
        <input v-model.number="form.port" type="number" min="1" max="65535" class="k-input" />
      </label>
      <label v-else class="k-field">
        <span>{{ t('services.connect.address', { type: TYPES[form.type].label }) }}</span>
        <input v-model="form.address" class="k-input" spellcheck="false" />
      </label>
      <label v-if="form.type === 'nginx'" class="k-field">
        <span>{{ t('sources.scrape.path') }}</span>
        <input v-model="form.path" class="k-input" spellcheck="false" />
      </label>
    </div>
    <small class="af__hint">{{ form.box ? t('services.connect.portHint') : t('services.connect.addressHint') }}</small>

    <template v-if="form.type !== 'nginx'">
      <button v-if="!expand" type="button" class="af__more" :aria-expanded="open" @click="open = !open">
        <ChevronRight :size="14" :class="{ 'is-open': open }" aria-hidden="true" />{{ t('services.connect.more') }}
      </button>
      <div v-if="open || expand" class="af__box">
        <div class="af__row">
          <label class="k-field">
            <span>{{ t('sources.scrape.username') }}</span>
            <input v-model="form.user" class="k-input" autocomplete="off" spellcheck="false" />
          </label>
          <label v-if="form.type === 'postgres'" class="k-field">
            <span>{{ t('services.connect.database') }}</span>
            <input v-model="form.database" class="k-input" placeholder="postgres" spellcheck="false" />
          </label>
        </div>
        <div class="k-field">
          <span>{{ t('services.connect.keep') }}</span>
          <UiSegmented
            v-model="form.keep"
            :options="[
              { value: 'hub', label: t('services.connect.keepHub') },
              { value: 'file', label: t('services.connect.keepFile') },
            ]"
            size="sm"
            :label="t('services.connect.keep')"
          />
        </div>
        <label v-if="form.keep === 'hub'" class="k-field">
          <span>{{ t('sources.scrape.password') }}</span>
          <input v-model="form.secret" type="password" class="k-input" autocomplete="new-password" :placeholder="saved ? t('sources.scrape.secretKept') : ''" />
          <small>{{ t('services.connect.keepHubHint') }}</small>
        </label>
        <label v-else class="k-field">
          <span>{{ t('services.connect.file') }}</span>
          <input v-model="form.secretFile" class="k-input" placeholder="orders-db" spellcheck="false" />
          <small>{{ t('services.connect.fileHint', { path: `/etc/kazami/secrets/${form.secretFile.trim() || 'orders-db'}` }) }}</small>
        </label>
        <div>
          <UiSwitch v-model="form.tls">{{ t('services.connect.tls') }}</UiSwitch>
          <small v-if="form.tls" class="af__hint">{{ t('services.connect.tlsHint') }}</small>
        </div>
      </div>
    </template>
    <p v-for="(text, name) in fields" :key="name" class="af__err" role="alert">{{ text }}</p>
  </div>
</template>

<style scoped>
.af {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.af__row {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

.af__row > .k-field {
  flex: 1 1 180px;
  min-width: 0;
}

.af small {
  display: block;
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.af__hint {
  margin-top: 4px;
}

.af__more {
  display: inline-flex;
  align-items: center;
  align-self: flex-start;
  gap: 6px;
  min-height: 30px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.af__more:hover {
  color: var(--color-ink-black);
}

.af__more svg {
  transition: transform 0.15s;
}

.af__more svg.is-open {
  transform: rotate(90deg);
}

.af__box {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 14px 16px;
  border-radius: 14px;
  background: var(--surface-card-mist);
}

.af__err {
  font-size: 13px;
  color: var(--crit-text);
}
</style>
