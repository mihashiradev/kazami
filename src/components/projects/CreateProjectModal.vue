<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Check, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import { useProjects } from '@backend/projects'
import { useAction } from '@/composables/useAction'
import { TINTS } from '@/lib/projectOptions'
import { liveTint } from '@/lib/tint'
import { t } from '@/i18n'

// New project: name, color and description. After creation, straight into the project,
// where the empty sections suggest how to add hosts and sources.
const open = defineModel('open', { type: Boolean, default: false })
const router = useRouter()
const pr = useProjects()
const { busy, error, run } = useAction()

const name = ref('')
const tint = ref('blue')
const description = ref('')
const input = ref(null)

watch(open, async (v) => {
  if (!v) return
  name.value = ''
  description.value = ''
  error.value = ''
  // A color no project has yet, so the new project stands out in the menu
  tint.value = TINTS.find((tn) => !pr.projects.value.some((p) => p.tint === tn.value))?.value ?? 'blue'
  await nextTick()
  input.value?.focus()
})

const taken = computed(() => pr.projects.value.some((p) => p.name.toLowerCase() === name.value.trim().toLowerCase()))
const valid = computed(() => name.value.trim().length > 0 && !taken.value)

async function create() {
  if (!valid.value) return
  const id = await run(() => pr.create({ name: name.value.trim(), tint: tint.value, description: description.value.trim() }))
  if (!id) return
  open.value = false
  router.push(`/projects/${id}`)
}
</script>

<template>
  <UiModal v-model:open="open" :width="520" :label="t('projects.list.newProject')">
    <div class="cpm">
      <header class="cpm__head tint-live" :style="liveTint(tint)">
        <UiLetterBadge :name="name || '?'" :tint="tint" size="lg" />
        <div>
          <h2>{{ name.trim() || t('projects.list.newProject') }}</h2>
          <p>{{ t('projects.create.subtitle') }}</p>
        </div>
        <button type="button" class="cpm__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="cpm__body">
        <label class="k-field">
          <span>{{ t('projects.form.name') }}</span>
          <input ref="input" v-model="name" class="k-input" maxlength="40" :placeholder="t('projects.create.namePlaceholder')" @keydown.enter="create" />
          <small v-if="taken" class="cpm__err">{{ t('projects.create.nameTaken') }}</small>
        </label>
        <div class="k-field">
          <span>{{ t('projects.form.color') }}</span>
          <div class="cpm__tints">
            <button
              v-for="tn in TINTS"
              :key="tn.value"
              type="button"
              class="cpm__tint"
              :class="[`tint-${tn.value}`, { 'is-on': tint === tn.value }]"
              :aria-pressed="tint === tn.value"
              :title="tn.label"
              @click="tint = tn.value"
            >
              <Check v-if="tint === tn.value" :size="14" />
            </button>
          </div>
        </div>
        <label class="k-field">
          <span>{{ t('projects.form.description') }} <small>{{ t('projects.create.optional') }}</small></span>
          <textarea v-model="description" class="k-input" rows="2" maxlength="200" :placeholder="t('projects.form.descriptionPlaceholder')" />
        </label>
      </div>

      <p v-if="error" class="cpm__err cpm__fail" role="alert">{{ error }}</p>

      <footer class="cpm__foot">
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="busy || !valid" @click="create">{{ t('projects.create.submit') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.cpm__head {
  position: relative;
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 22px 56px 20px 24px;
  color: var(--t-ink);
  background: var(--t-bg);
}

.cpm__head h2 {
  font-family: Georgia, ui-serif, serif;
  font-size: 22px;
  font-weight: 400;
  color: var(--color-ink-black);
  overflow-wrap: anywhere;
}

.cpm__head p {
  margin-top: 2px;
  font-size: 12.5px;
  color: var(--t-mid);
}

.cpm__x {
  position: absolute;
  top: 14px;
  right: 14px;
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--t-mid);
}

.cpm__x:hover {
  color: var(--color-ink-black);
  background: rgb(255 255 255 / 0.6);
}

.cpm__body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 20px 24px;
}

.cpm__err {
  color: var(--status-crit) !important;
}

.cpm__tints {
  display: flex;
  gap: 8px;
}

.cpm__tint {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 50%;
  color: #fff;
  background: var(--t-badge);
  box-shadow: 0 0 0 2px var(--color-paper-white);
  transition: box-shadow 0.2s, transform 0.2s var(--ease-out);
}

.cpm__tint:hover {
  transform: scale(1.08);
}

.cpm__tint.is-on {
  box-shadow: 0 0 0 2px var(--color-paper-white), 0 0 0 4px var(--t-badge);
}

.cpm__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 14px 24px 20px;
}

.cpm__fail {
  padding: 0 24px 12px;
}
</style>
