<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { LoaderCircle, X } from 'lucide-vue-next'
import { useClusterConnect } from '@backend/clusters'
import UiButton from '@/components/ui/UiButton.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { CLUSTER_KIND, PLACES } from '@/lib/clusters'
import { t } from '@/i18n'

// Connect a cluster: the kind, a couple of questions and a command. Swarm and Kubernetes put the agent on all servers themselves, new ones too.
// The window waits for the first data and opens the cluster page
const open = defineModel('open', { type: Boolean, default: false })
const { projects, command, found, note } = useClusterConnect()
const router = useRouter()

const KINDS = Object.entries(CLUSTER_KIND).map(([value, label]) => ({ value, label }))
const places = PLACES.map((value) => ({ value, label: t(`clusters.connect.${value}`) }))
const FREE_FOLDERS = 'kubectl label namespace kazami pod-security.kubernetes.io/enforce=privileged'
const form = reactive({ kind: 'swarm', project: '', cluster: '', place: 'plain' })
const kube = computed(() => form.kind === 'kubernetes')

const ways = ref([]) // commands: Helm or kubectl
const way = ref('')
const code = computed(() => ways.value.find((w) => w.value === way.value)?.code ?? '')
const busy = ref(false)
const error = ref('')
// Projects may arrive later than the window opens
watch([open, () => projects.value[0]?.value], ([v, first], [was]) => {
  if (!v) return
  if (!was || !form.project) form.project = first ?? ''
  if (!was) (ways.value = []), (error.value = '')
}, { immediate: true })
async function make() {
  busy.value = true
  error.value = ''
  try {
    ways.value = await command({ ...form, cluster: form.cluster.trim() })
    way.value = ways.value[0].value
  } catch (e) {
    error.value = e.text ?? String(e)
  } finally {
    busy.value = false
  }
}
const ready = computed(() => (open.value && code.value ? found.value : null))
watch(ready, (id) => {
  if (!id) return
  open.value = false
  router.push(`/clusters/${id}`)
})
</script>

<template>
  <UiModal v-model:open="open" :width="660" :max-height="760" :label="t('clusters.connect.title')">
    <div class="cc">
      <header>
        <h2>{{ code ? CLUSTER_KIND[form.kind] : t('clusters.connect.title') }}</h2>
        <button type="button" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>
      <form id="cc-form" class="cc__body" @submit.prevent="make">
        <template v-if="!code">
          <div><UiSegmented v-model="form.kind" :options="KINDS" size="sm" :label="t('clusters.connect.kind')" /></div>
          <p>{{ t(kube ? 'clusters.connect.kubeLead' : 'clusters.connect.lead') }}</p>
          <label v-if="projects.length > 1" class="cc__f">
            <span>{{ t('clusters.connect.project') }}</span>
            <UiSelect v-model="form.project" :options="projects" />
          </label>
          <template v-if="kube">
            <label class="cc__f">
              <span>{{ t('clusters.connect.place') }}</span>
              <UiSelect v-model="form.place" :options="places" />
            </label>
            <label class="cc__f">
              <span>{{ t('clusters.connect.name') }}</span>
              <input v-model="form.cluster" maxlength="56" autocomplete="off" spellcheck="false" />
              <small>{{ t('clusters.connect.nameHint') }}</small>
            </label>
          </template>
          <p v-if="error" class="cc__error" role="alert">{{ error }}</p>
        </template>
        <template v-else>
          <div v-if="ways.length > 1"><UiSegmented v-model="way" :options="ways" size="sm" :label="t('clusters.connect.command')" /></div>
          <p>{{ t(kube ? 'clusters.connect.kubeRun' : 'clusters.connect.run') }}</p>
          <UiCodeBlock :code="code" />
          <p v-if="kube && code.includes(' deploy/')" class="cc__soft">{{ t('clusters.connect.fromSource') }}</p>
          <template v-if="kube && way === 'helm' && form.place === 'plain'">
            <p class="cc__soft">{{ t('clusters.connect.kubeWhy') }}</p>
            <UiCodeBlock :code="FREE_FOLDERS" />
          </template>
          <p class="cc__wait"><LoaderCircle v-if="!note" :size="15" />{{ note || t('clusters.connect.wait') }}</p>
        </template>
        <ul v-if="kube">
          <li>{{ t('clusters.connect.kubeReads') }}</li>
          <li v-if="form.place === 'managed'">{{ t('clusters.connect.managedWhy') }}</li>
        </ul>
        <ul v-else>
          <li>{{ t('clusters.connect.reads') }}</li>
          <li>{{ t('clusters.connect.already') }}</li>
        </ul>
      </form>
      <footer>
        <UiButton variant="ghost" @click="open = false">{{ t(code ? 'common.close' : 'common.cancel') }}</UiButton>
        <UiButton v-if="!code" variant="primary" type="submit" form="cc-form" :disabled="busy">{{ t('clusters.connect.show') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.cc {
  display: flex;
  flex-direction: column;
  min-height: 0;
}

header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 10px 24px;
}

h2 {
  font-size: 17px;
  font-weight: 500;
}

header button {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

header button:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.cc__body {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-height: 0;
  overflow-y: auto;
  padding: 0 24px 20px;
  font-size: 13.5px;
  line-height: 1.5;
}

.cc__f {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.cc__f span {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.cc__f input {
  height: 34px;
  padding: 0 12px;
  border: 0;
  border-radius: 9px;
  outline: none;
  font: inherit;
  background: var(--surface-card-mist);
}

.cc__f input:focus-visible {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.cc__f small,
.cc__soft {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.cc__wait {
  display: flex;
  align-items: center;
  gap: 9px;
}

.cc__wait svg {
  flex: none;
  animation: cc-spin 1.1s linear infinite;
}

@keyframes cc-spin {
  to {
    transform: rotate(1turn);
  }
}

ul {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-left: 18px;
  font-size: 13px;
  list-style: disc;
  color: var(--color-slate-gray);
}

.cc__error {
  color: var(--status-crit);
}

footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}
</style>
