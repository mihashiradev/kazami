<script setup>
import { computed, nextTick, onMounted, ref } from 'vue'
import { Check } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import { seeded } from '@/lib/random'
import { t } from '@/i18n'

// Connecting an authenticator app: QR (demo pattern), a key for manual entry,
// code verification, then recovery codes, shown only once.
const props = defineProps({ email: { type: String, required: true } })
const emit = defineEmits(['done', 'cancel'])

const rnd = seeded(`${props.email}${Date.now()}`)
const ABC = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
const secret = Array.from({ length: 32 }, () => ABC[Math.floor(rnd() * ABC.length)]).join('')
const secretShown = secret.match(/.{4}/g).join(' ')

// A 25×25 pattern with three "eyes" in the corners: it looks like a QR code but is not one
const N = 25
const cells = computed(() => {
  const r = seeded(secret)
  const out = []
  const eye = (x, y) => [[0, 0], [N - 7, 0], [0, N - 7]].some(([ex, ey]) => x >= ex && x < ex + 7 && y >= ey && y < ey + 7)
  for (let y = 0; y < N; y++) for (let x = 0; x < N; x++) if (!eye(x, y) && r() > 0.52) out.push([x, y])
  return out
})
const eyes = [[0, 0], [N - 7, 0], [0, N - 7]]

const code = ref('')
const error = ref('')
const input = ref(null)
const step = ref('scan') // scan | codes
const recovery = Array.from({ length: 8 }, () => {
  const part = () => Array.from({ length: 4 }, () => 'abcdefghjkmnpqrstuvwxyz23456789'[Math.floor(rnd() * 31)]).join('')
  return `${part()}-${part()}`
})

onMounted(() => nextTick(() => input.value?.focus()))

function verify() {
  code.value = code.value.replace(/\D/g, '').slice(0, 6)
  if (code.value.length !== 6) return (error.value = t('account.mfa.enterCode'))
  error.value = ''
  step.value = 'codes'
}
</script>

<template>
  <div class="mfa">
    <template v-if="step === 'scan'">
      <svg class="mfa__qr" :viewBox="`-2 -2 ${N + 4} ${N + 4}`" role="img" :aria-label="t('account.mfa.qrLabel')">
        <rect x="-2" y="-2" :width="N + 4" :height="N + 4" fill="#fff" />
        <rect v-for="[x, y] in cells" :key="`${x}.${y}`" :x="x" :y="y" width="1" height="1" />
        <g v-for="[x, y] in eyes" :key="`e${x}.${y}`">
          <rect :x="x + 0.5" :y="y + 0.5" width="6" height="6" fill="none" stroke="currentColor" stroke-width="1" />
          <rect :x="x + 2" :y="y + 2" width="3" height="3" />
        </g>
      </svg>
      <div class="mfa__steps">
        <p>{{ t('account.mfa.step1') }}</p>
        <p class="mfa__key">
          {{ t('account.mfa.manualKey') }}
          <span><code>{{ secretShown }}</code><UiCopyButton :text="secret" compact /></span>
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
            @keydown.enter="verify"
          />
          <UiButton variant="primary" size="sm" @click="verify">{{ t('account.mfa.confirm') }}</UiButton>
          <UiButton variant="quiet" size="sm" @click="emit('cancel')">{{ t('common.cancel') }}</UiButton>
        </div>
        <small v-if="error" class="mfa__err">{{ error }}</small>
        <small v-else class="mfa__demo">{{ t('account.mfa.demo') }}</small>
      </div>
    </template>

    <template v-else>
      <div class="mfa__done">
        <p><Check :size="16" />{{ t('account.mfa.connected') }}</p>
        <ol class="mfa__codes tnum">
          <li v-for="c in recovery" :key="c"><code>{{ c }}</code></li>
        </ol>
        <div class="spage__inline">
          <UiCopyButton :text="recovery.join('\n')" :label="t('account.mfa.copyCodes')" />
          <UiButton variant="primary" size="sm" @click="emit('done')">{{ t('account.mfa.savedCodes') }}</UiButton>
        </div>
      </div>
    </template>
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
  color: var(--color-ink-black);
  fill: currentColor;
  border-radius: 10px;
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

.mfa__codes {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  gap: 6px;
  padding: 0;
  list-style: none;
}

.mfa__codes code {
  display: block;
  padding: 6px 10px;
  border-radius: 8px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 13px;
  background: var(--surface-card-mist);
}

.spage__inline {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
</style>
