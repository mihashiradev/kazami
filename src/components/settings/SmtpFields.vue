<script setup>
import { computed, ref, watch } from 'vue'
import { TriangleAlert } from 'lucide-vue-next'
import SetupField from '@/components/setup/SetupField.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { t } from '@/i18n'

// SMTP mail server fields, shared by the setup wizard and "Settings" → "General".
// config: { host, port, security, user, from }; the password is separate, it goes to the hub and is not kept in the interface.
const config = defineModel('config', { type: Object, required: true })
const password = defineModel('password', { type: String, default: '' })
const props = defineProps({
  errors: { type: Object, default: () => ({}) },
  passwordLast4: { type: String, default: null }, // the password is already saved on the hub; a short one has no tail, so an empty string
})

const SECURITY = [
  { value: 'starttls', label: 'STARTTLS', port: 587 },
  { value: 'tls', label: 'TLS', port: 465 },
  { value: 'none', label: t('smtp.none'), port: 25 },
]
const DEFAULT_PORTS = SECURITY.map((s) => s.port)
const security = computed({
  get: () => config.value.security,
  set(v) {
    // The default port follows the encryption, a custom one is left alone
    if (DEFAULT_PORTS.includes(Number(config.value.port))) config.value.port = SECURITY.find((s) => s.value === v).port
    config.value.security = v
  },
})

const editing = ref(props.passwordLast4 === null)
// The server address has changed: the hub asks to enter the password again
watch(() => props.errors.password, (e) => e && (editing.value = true))
</script>

<template>
  <div class="smtp-wrap">
  <div class="smtp">
    <SetupField :label="t('smtp.host')" :error="errors.host" class="smtp__host">
      <input v-model.trim="config.host" class="k-input is-mono" placeholder="smtp.company.com" autocomplete="off" spellcheck="false" />
    </SetupField>
    <SetupField :label="t('smtp.port')" :error="errors.port">
      <input v-model.number="config.port" class="k-input is-mono tnum" inputmode="numeric" />
    </SetupField>
    <SetupField :label="t('smtp.security')" tag="div" class="smtp__wide">
      <UiSegmented v-model="security" :options="SECURITY" size="sm" :label="t('smtp.security')" />
    </SetupField>
    <Transition name="smtp-warn">
      <p v-if="config.security === 'none'" class="smtp__warn smtp__wide"><TriangleAlert :size="15" />{{ t('smtp.insecure') }}</p>
    </Transition>
    <SetupField :label="t('smtp.user')" :optional="t('smtp.userPh')">
      <input v-model.trim="config.user" class="k-input" autocomplete="off" spellcheck="false" />
    </SetupField>
    <SetupField :label="t('smtp.password')" :error="errors.password" :tag="editing ? 'label' : 'div'">
      <SecretInput v-if="editing" v-model="password" autocomplete="new-password" :invalid="!!errors.password" />
      <span v-else class="smtp__set">
        <code>{{ passwordLast4 ? t('smtp.passwordSet', { last4: passwordLast4 }) : t('smtp.passwordHidden') }}</code>
        <UiButton variant="quiet" size="sm" @click="editing = true">{{ t('smtp.change') }}</UiButton>
      </span>
    </SetupField>
    <SetupField :label="t('smtp.from')" :error="errors.from" class="smtp__wide">
      <input v-model.trim="config.from" class="k-input" type="email" placeholder="kazami@company.com" autocomplete="off" spellcheck="false" />
    </SetupField>
  </div>
  </div>
</template>

<style scoped>
.smtp-wrap {
  container-type: inline-size;
}

.smtp {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 16px;
}

.smtp__host {
  grid-column: span 1;
}

.smtp__wide {
  grid-column: 1 / -1;
}

.smtp__warn {
  display: flex;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--warn-deep);
  background: color-mix(in srgb, var(--status-warn) 14%, transparent);
}

.smtp__warn svg {
  flex: none;
  margin-top: 1px;
}

.smtp__set {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 40px;
  padding: 0 6px 0 12px;
  border-radius: 10px;
  background: var(--surface-card-mist);
}

.smtp__set code {
  font-size: 12.5px;
}

.smtp-warn-enter-active,
.smtp-warn-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.smtp-warn-enter-from,
.smtp-warn-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

@container (max-width: 460px) {
  .smtp {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
