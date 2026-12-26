<script setup>
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { X } from 'lucide-vue-next'
import { link, useServices } from '@backend/services'
import UiButton from '@/components/ui/UiButton.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useAction } from '@/composables/useAction'
import { t } from '@/i18n'

// In which containers the program that sends data itself runs. After the choice it is one service
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ service: { type: Object, required: true } })

const router = useRouter()
const { rows } = useServices()
const { busy, error, run, clear } = useAction()
const picked = ref('')
const options = computed(() =>
  rows.value
    .filter((s) => s.origin === 'container' && s.project.id === props.service.project.id)
    .sort((a, b) => (b.name === props.service.name) - (a.name === props.service.name) || a.name.localeCompare(b.name, 'en', { numeric: true }))
    .map((s) => ({ value: s.id, label: [s.name, s.stack, s.hosts.length > 2 ? t('services.hosts', s.hosts.length) : s.hosts.join(', ')].filter(Boolean).join(' · ') })),
)
watch(open, (v) => v && (clear(), (picked.value = options.value[0]?.value ?? '')))

async function save() {
  const id = await run(() => link(props.service, picked.value))
  if (!id) return
  open.value = false
  router.replace(`/services/${id}`) // the former service no longer exists
}
</script>

<template>
  <UiModal v-model:open="open" :width="500" :label="t('services.link.title', { name: service.name })">
    <div class="lm">
      <header>
        <h2>{{ t('services.link.title', { name: service.name }) }}</h2>
        <button type="button" class="lm__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>
      <div class="lm__body">
        <p>{{ t('services.link.text') }}</p>
        <label v-if="options.length" class="k-field"><span>{{ t('services.link.pick') }}</span><UiSelect v-model="picked" :options="options" /></label>
        <p v-else class="lm__note">{{ t('services.link.none', { project: service.project.name }) }}</p>
        <p class="lm__note">{{ t('services.link.auto') }}</p>
        <p v-if="error" class="lm__error" role="alert">{{ error }}</p>
      </div>
      <footer>
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="!picked || busy" @click="save">{{ t('services.link.save') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.lm header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.lm h2 {
  font-size: 17px;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.lm__x {
  display: grid;
  place-items: center;
  flex: none;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.lm__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.lm__body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 20px 24px;
  font-size: 13.5px;
  line-height: 1.5;
}

.lm__note {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.lm__error {
  color: var(--crit-text);
}

.lm footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}
</style>
