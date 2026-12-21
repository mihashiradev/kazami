<script setup>
import { nextTick, onMounted, ref } from 'vue'
import { ArrowLeft, X } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import { useAction } from '@/composables/useAction'
import { useOrganizations } from '@/composables/useOrganizations'
import { t } from '@/i18n'

// The "New organization" form is the same in the switcher at the top left and in the settings.
// In the switcher on the left there is a "back to list" arrow, in the settings window a cross.
const props = defineProps({
  initialName: { type: String, default: '' },
  dismiss: { type: String, default: 'back' }, // back | close
})
const emit = defineEmits(['cancel', 'created'])
const { create, select } = useOrganizations()
const { busy, error, run } = useAction()

const name = ref(props.initialName)
const input = ref(null)
onMounted(() => nextTick(() => input.value?.focus()))

async function submit() {
  if (!name.value.trim()) return
  const org = await run(async () => {
    const created = await create(name.value.trim())
    await select(created)
    return created
  })
  if (org) emit('created', org)
}
defineExpose({ focus: () => input.value?.focus() })
</script>

<template>
  <form class="org-create" @submit.prevent="submit">
    <div class="org-create__head">
      <button type="button" class="org-back" :aria-label="dismiss === 'back' ? t('orgs.backToList') : t('common.close')" @click="emit('cancel')">
        <ArrowLeft v-if="dismiss === 'back'" />
        <X v-else />
      </button>
      <span>{{ t('orgs.new') }}</span>
    </div>
    <div class="org-create__field">
      <UiLetterBadge :name="name || '?'" tint="ink" size="md" />
      <input
        ref="input"
        v-model="name"
        class="org-create__input"
        :placeholder="t('orgs.namePlaceholder')"
        :aria-label="t('orgs.namePlaceholder')"
        maxlength="60"
        @keydown.enter.prevent="submit"
      />
    </div>
    <p v-if="error" class="org-create__err" role="alert">{{ error }}</p>
    <p v-else class="org-create__hint">{{ t('orgs.hint') }}</p>
    <div class="org-create__actions">
      <UiButton size="sm" @click="emit('cancel')">{{ t('common.cancel') }}</UiButton>
      <UiButton size="sm" variant="primary" :disabled="busy || !name.trim()" @click="submit">{{ t('common.create') }}</UiButton>
    </div>
  </form>
</template>

<style scoped>
.org-create {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 4px;
}

.org-create__head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13.5px;
  font-weight: 500;
}

.org-back {
  width: 26px;
  height: 26px;
  display: grid;
  place-items: center;
  border-radius: 8px;
  color: var(--color-slate-gray);
}

.org-back:hover {
  background: var(--hover-bg);
}

.org-back svg {
  width: 15px;
  height: 15px;
}

.org-create__field {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 42px;
  padding: 0 10px;
  border-radius: 12px;
  border: 1px solid var(--border-hairline);
  transition: border-color 0.15s;
}

.org-create__field:focus-within {
  border-color: var(--color-ink-black);
}

.org-create__input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: transparent;
  font-size: 14px;
}

.org-create__err {
  font-size: 12px;
  line-height: 1.45;
  color: var(--status-crit);
}

.org-create__hint {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.org-create__actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}

.org-create__actions :deep(button:disabled) {
  opacity: 0.4;
  pointer-events: none;
}
</style>
