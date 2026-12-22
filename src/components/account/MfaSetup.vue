<script setup>
import { computed, nextTick, ref } from 'vue'
import { Check } from 'lucide-vue-next'
import { encode } from 'uqr'
import RecoveryCodes from './RecoveryCodes.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import { useAuth } from '@/composables/useAuth'
import { DEMO } from '@/data/instance'
import { t } from '@/i18n'

// Connecting an authenticator app: QR, a key for manual entry,
// code verification, then recovery codes, shown only once.
defineProps({ cancelLabel: { type: String, default: () => t('common.cancel') } })
const emit = defineEmits(['done', 'cancel'])
const auth = useAuth()

const setup = ref(null) // { secret, uri }
const recovery = ref(null)
const code = ref('')
const error = ref('')
const busy = ref(false)
const input = ref(null)

auth.startMfa().then(
  async (v) => {
    setup.value = v
    await nextTick()
    input.value?.focus()
  },
  (e) => (error.value = e.text),
)
const secretShown = computed(() => setup.value.secret.match(/.{1,4}/g).join(' '))

// QR as a single path: cell by cell
const qr = computed(() => {
  const { size, data } = encode(setup.value.uri, { border: 2 })
  const path = data.flatMap((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : ''))).join('')
  return { size, path }
})

async function verify() {
  if (busy.value) return
  code.value = code.value.replace(/\D/g, '').slice(0, 6)
  if (code.value.length !== 6) return (error.value = t('account.mfa.enterCode'))
  error.value = ''
  busy.value = true
  try {
    recovery.value = await auth.confirmMfa(code.value)
  } catch (e) {
    error.value = e.text ?? String(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="mfa">
    <div v-if="recovery" class="mfa__done">
      <p><Check :size="16" />{{ t('account.mfa.connected') }}</p>
      <RecoveryCodes :codes="recovery" @done="emit('done')" />
    </div>

    <template v-else-if="setup">
      <svg class="mfa__qr" :viewBox="`0 0 ${qr.size} ${qr.size}`" shape-rendering="crispEdges" role="img" :aria-label="t('account.mfa.qrLabel')">
        <path :d="qr.path" />
      </svg>
      <div class="mfa__steps">
        <p>{{ t('account.mfa.step1') }}</p>
        <p class="mfa__key">
          {{ t('account.mfa.manualKey') }}
          <span><code>{{ secretShown }}</code><UiCopyButton :text="setup.secret" compact /></span>
        </p>
        <p>{{ t('account.mfa.step2') }}</p>
        <div class="mfa__verify">
          <input
            ref="input"
            v-model="code"
            class="k-input mfa__code tnum"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength="7"
            placeholder="000000"
            :aria-label="t('account.mfa.enterCode')"
            @keydown.enter="verify"
          />
          <UiButton variant="primary" size="sm" :disabled="busy" @click="verify">{{ t('account.mfa.confirm') }}</UiButton>
          <UiButton variant="quiet" size="sm" @click="emit('cancel')">{{ cancelLabel }}</UiButton>
        </div>
        <small v-if="error" class="mfa__err" role="alert">{{ error }}</small>
        <small v-else-if="DEMO" class="mfa__demo">{{ t('account.mfa.demo') }}</small>
      </div>
    </template>

    <small v-else-if="error" class="mfa__err" role="alert">{{ error }}</small>
  </div>
</template>

<style scoped>
.mfa {
  display: flex;
  flex-wrap: wrap;
  gap: 20px;
  padding: 16px;
  border-radius: 14px;
  background: var(--color-paper-white);
}

.mfa__qr {
  flex: none;
  width: 148px;
  height: 148px;
  fill: #17191c;
  border-radius: 10px;
  background: #fff; /* not all scanners read an inverted code */
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.mfa__steps {
  display: flex;
  flex: 1 1 260px;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
  font-size: 13px;
  line-height: 1.5;
}

.mfa__key {
  color: var(--color-slate-gray);
}

.mfa__key span {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: 2px;
}

.mfa__key code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  color: var(--color-ink-black);
  word-break: break-all;
}

.mfa__verify {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.mfa__code {
  width: 120px;
  font-size: 16px;
  letter-spacing: 3px;
  text-align: center;
  background: var(--surface-card-mist) !important;
}

.mfa__err {
  font-size: 12px;
  color: var(--status-crit);
}

.mfa__demo {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.mfa__done {
  display: flex;
  flex-direction: column;
  gap: 12px;
  font-size: 13px;
}

.mfa__done p {
  display: flex;
  gap: 8px;
  line-height: 1.5;
}

.mfa__done p svg {
  flex: none;
  margin-top: 2px;
  color: var(--status-ok);
}
</style>
