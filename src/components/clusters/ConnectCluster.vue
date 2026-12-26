<script setup>
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { LoaderCircle, X } from 'lucide-vue-next'
import { useClusterConnect } from '@backend/clusters'
import UiButton from '@/components/ui/UiButton.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { t } from '@/i18n'

// Connect Docker Swarm: one command on a manager server, Swarm installs the agent on the others itself.
// The window waits for the first data and opens the cluster page
const open = defineModel('open', { type: Boolean, default: false })
const { projects, command, found, note } = useClusterConnect()
const router = useRouter()

const project = ref('')
const code = ref('')
const busy = ref(false)
const error = ref('')
// Projects may arrive later than the window opens
watch([open, () => projects.value[0]?.value], ([v, first], [was]) => {
  if (!v) return
  if (!was || !project.value) project.value = first ?? ''
  if (!was) code.value = error.value = ''
}, { immediate: true })
async function make() {
  busy.value = true
  error.value = ''
  try {
    code.value = await command(project.value)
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
  <UiModal v-model:open="open" :width="660" :max-height="720" :label="t('clusters.connect.title')">
    <div class="cc">
      <header>
        <h2>{{ t('clusters.connect.title') }}</h2>
        <button type="button" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>
      <div class="cc__body">
        <p>{{ t('clusters.connect.lead') }}</p>
        <template v-if="!code">
          <label v-if="projects.length > 1" class="cc__f">
            <span>{{ t('clusters.connect.project') }}</span>
            <UiSelect v-model="project" :options="projects" />
          </label>
          <p v-if="error" class="cc__error" role="alert">{{ error }}</p>
        </template>
        <template v-else>
          <p>{{ t('clusters.connect.run') }}</p>
          <UiCodeBlock :code="code" />
          <p class="cc__wait"><LoaderCircle v-if="!note" :size="15" />{{ note || t('clusters.connect.wait') }}</p>
        </template>
        <ul>
          <li>{{ t('clusters.connect.reads') }}</li>
          <li>{{ t('clusters.connect.already') }}</li>
          <i18n-t keypath="clusters.connect.kubernetes" tag="li">
            <template #link><RouterLink to="/help/clusters" @click="open = false">{{ t('clusters.connect.kubernetesLink') }}</RouterLink></template>
          </i18n-t>
        </ul>
      </div>
      <footer>
        <UiButton variant="ghost" @click="open = false">{{ t(code ? 'common.close' : 'common.cancel') }}</UiButton>
        <UiButton v-if="!code" variant="primary" :disabled="busy" @click="make">{{ t('clusters.connect.show') }}</UiButton>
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

li a {
  text-decoration: underline;
  text-underline-offset: 3px;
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
