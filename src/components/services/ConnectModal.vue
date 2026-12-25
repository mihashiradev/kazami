<script setup>
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Check, X } from 'lucide-vue-next'
import { addProgram, checkAccess, connect, useServices } from '@backend/services'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiStepper from '@/components/ui/UiStepper.vue'
import { TYPES } from '@/lib/services'
import { t } from '@/i18n'

// Program readings: a command that gives read-only access, and a check.
// Without service it is a new service: a program on a host without a container, the first step chooses what and where
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ service: { type: Object, default: null } })

const router = useRouter()
const { hosts } = useServices()
const step = ref('access')
const draft = ref({ type: 'postgres', host: '', name: '' })
const address = ref('')
const password = ref('')
const checking = ref(false)
const result = ref(null)

const type = computed(() => props.service?.type ?? draft.value.type)
const label = computed(() => TYPES[type.value].label)
const steps = computed(() => [...(props.service ? [] : ['what']), 'access', 'check'])
const at = computed(() => steps.value.indexOf(step.value))
const NAMES = { what: t('services.connect.stepWhat'), access: t('services.connect.stepAccess'), check: t('services.connect.stepCheck') }
const hostOptions = computed(() => hosts.value.filter((h) => h.host.online).map((h) => h.id))
const typeOptions = Object.entries(TYPES).map(([value, x]) => ({ value, label: x.label }))

watch(open, (v) => {
  if (!v) return
  step.value = steps.value[0]
  draft.value = { type: 'postgres', host: hostOptions.value[0], name: '' }
  password.value = Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, '0')).join('')
  result.value = null
})
watch([type, open], () => (address.value = `127.0.0.1:${TYPES[type.value].port}`), { immediate: true })
watch(address, () => (result.value = null))

const code = computed(
  () =>
    ({
      postgres: `CREATE USER kazami WITH PASSWORD '${password.value}';\nGRANT pg_monitor TO kazami;`,
      mysql: `CREATE USER 'kazami'@'%' IDENTIFIED BY '${password.value}' WITH MAX_USER_CONNECTIONS 3;\nGRANT PROCESS, REPLICATION CLIENT ON *.* TO 'kazami'@'%';\nGRANT SELECT ON performance_schema.* TO 'kazami'@'%';`,
      redis: `ACL SETUSER kazami on >${password.value} -@all +ping +info +config|get +slowlog +latency`,
      nginx: 'server {\n  listen 127.0.0.1:80;\n  location = /stub_status {\n    stub_status;\n    allow 127.0.0.1;\n    deny all;\n  }\n}',
    })[type.value],
)

async function check() {
  checking.value = true
  result.value = null
  result.value = await checkAccess(type.value, address.value)
  checking.value = false
}
function next() {
  if (step.value === 'check') return finish()
  step.value = steps.value[at.value + 1]
}
function finish() {
  const id = props.service ? props.service.id : addProgram({ ...draft.value, name: draft.value.name.trim(), address: address.value })
  if (props.service) connect(props.service, address.value)
  open.value = false
  router.push(`/services/${id}`)
}
const blocked = computed(() => (step.value === 'what' ? !draft.value.name.trim() : step.value === 'check' ? !result.value?.ok : false))
</script>

<template>
  <UiModal v-model:open="open" :width="600" :max-height="760" :label="service ? t('services.connect.title', { type: label }) : t('services.connect.titleAdd')">
    <div class="cm">
      <header class="cm__head">
        <div>
          <h2>{{ service ? t('services.connect.title', { type: label }) : t('services.connect.titleAdd') }}</h2>
          <p>{{ service ? t('services.connect.subtitle') : t('services.connect.subtitleAdd') }}</p>
        </div>
        <button type="button" class="cm__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="cm__body">
        <UiStepper :steps="steps.map((s) => NAMES[s])" :current="at" />

        <template v-if="step === 'what'">
          <label class="k-field"><span>{{ t('services.connect.type') }}</span><UiSelect v-model="draft.type" :options="typeOptions" /></label>
          <label class="k-field"><span>{{ t('services.connect.host') }}</span><UiSelect v-model="draft.host" :options="hostOptions" /></label>
          <label class="k-field"><span>{{ t('services.connect.name') }}</span><input v-model="draft.name" class="k-input" placeholder="orders-db" /></label>
        </template>

        <template v-else-if="step === 'access'">
          <p>{{ t(`services.connect.access.${type}`) }}</p>
          <UiCodeBlock :code="code" :title="type === 'nginx' ? 'nginx.conf' : type === 'redis' ? 'redis-cli' : 'SQL'" />
          <p v-if="type !== 'nginx'" class="cm__note">{{ t('services.connect.password') }}</p>
        </template>

        <template v-else>
          <label class="k-field">
            <span>{{ t('services.connect.address', { type: label }) }}</span>
            <span class="cm__check">
              <input v-model="address" class="k-input" spellcheck="false" @keydown.enter="check" />
              <UiButton variant="ghost" :disabled="checking || !address.trim()" @click="check">{{ checking ? t('services.connect.checking') : t('services.connect.check') }}</UiButton>
            </span>
            <small>{{ t('services.connect.addressHint') }}</small>
          </label>
          <p v-if="result" class="cm__result" :class="result.ok ? 'is-ok' : 'is-crit'" role="status">
            <component :is="result.ok ? Check : X" :size="16" aria-hidden="true" />{{ result.ok ? t('services.connect.ok', { type: label }) : result.text }}
          </p>
        </template>
      </div>

      <footer class="cm__foot">
        <UiButton variant="ghost" @click="at ? (step = steps[at - 1]) : (open = false)">{{ at ? t('services.connect.back') : t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="blocked" @click="next">{{ step === 'check' ? t('services.connect.done') : t('services.connect.next') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.cm {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.cm__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.cm__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.cm__head p {
  margin-top: 4px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.cm__x {
  display: grid;
  place-items: center;
  flex: none;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.cm__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.cm__body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-height: 300px;
  overflow-y: auto;
  padding: 20px 24px;
  font-size: 13.5px;
  line-height: 1.5;
}

.cm__note,
.k-field small {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.cm__check {
  display: flex;
  gap: 8px;
}

.cm__check .k-input {
  flex: 1;
  min-width: 0;
}

.cm__result {
  display: flex;
  gap: 9px;
  padding: 11px 14px;
  border-radius: 12px;
}

.cm__result svg {
  flex: none;
  margin-top: 2px;
}

.cm__result.is-ok {
  background: color-mix(in srgb, var(--status-ok) 11%, transparent);
}

.cm__result.is-ok svg {
  color: var(--status-ok);
}

.cm__result.is-crit {
  color: var(--crit-text);
  background: color-mix(in srgb, var(--status-crit) 9%, transparent);
}

.cm__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}
</style>
