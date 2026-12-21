<script setup>
import { computed, ref, watch } from 'vue'
import { KeyRound, X } from 'lucide-vue-next'
import { useIngestKeys } from '@backend/ingestKeys'
import IngestExamples from '@/components/sources/IngestExamples.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import { useAction } from '@/composables/useAction'
import { t } from '@/i18n'
import { richText } from '@/lib/sources'

// A new ingest key: what it is for and which project the data belongs to
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  project: { type: String, default: null }, // the default project (the window is opened from a project page)
  api: { type: Object, default: () => useIngestKeys() }, // the list the key will be added to
})

const name = ref('')
const project = ref(null)
const secret = ref('')
const creating = useAction()

watch(
  open,
  (v) => {
    if (!v) return
    name.value = ''
    project.value = props.project ?? props.api.projects.value[0]?.id ?? null
    secret.value = ''
    creating.error.value = ''
    creating.fields.value = {}
  },
  { immediate: true },
)

const valid = computed(() => name.value.trim().length > 0)
async function create() {
  if (!valid.value) return
  const made = await creating.run(() => props.api.create({ name: name.value.trim(), project: project.value }))
  if (made) secret.value = made
}
</script>

<template>
  <UiModal v-model:open="open" :width="600" :label="t('sources.tokenModal.title')">
    <div class="tkm">
      <header class="tkm__head">
        <h2><KeyRound :size="18" />{{ t('sources.tokenModal.title') }}</h2>
        <button type="button" class="tkm__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div v-if="!secret" class="tkm__body">
        <label class="k-field">
          <span>{{ t('sources.tokenModal.purpose') }}</span>
          <input v-model="name" class="k-input" maxlength="60" :placeholder="t('sources.tokenModal.purposePlaceholder')" @keydown.enter="create" />
          <small v-if="creating.fields.value.name" class="tkm__err">{{ creating.fields.value.name }}</small>
        </label>
        <div class="k-field">
          <span>{{ t('sources.tokenModal.project') }}</span>
          <div class="tkm__projects">
            <button v-for="p in api.projects.value" :key="p.id" type="button" :class="{ 'is-on': project === p.id }" :aria-pressed="project === p.id" @click="project = p.id">
              <UiLetterBadge :letter="p.letter" :tint="p.tint" size="sm" />{{ p.name }}
            </button>
            <button v-if="api.everywhere.value" type="button" :class="{ 'is-on': project === null }" :aria-pressed="project === null" @click="project = null">
              {{ t('sources.tokenModal.noProject') }}
            </button>
          </div>
          <small v-if="project === null">{{ api.noProjectHint }}</small>
        </div>
        <p v-if="creating.error.value && !creating.fields.value.name" class="tkm__err" role="alert">{{ creating.error.value }}</p>
      </div>

      <div v-else class="tkm__body">
        <p class="tkm__warn">{{ t('sources.tokenModal.warn') }}</p>
        <div class="tkm__secret">
          <code>{{ secret }}</code>
          <UiCopyButton :text="secret" />
        </div>
        <p class="tkm__muted">
          <template v-for="(part, i) in richText('sources.tokenModal.usage', { header: 'Authorization: Bearer …' })" :key="i"><code v-if="part.code">{{ part.code }}</code><template v-else>{{ part.text }}</template></template>
        </p>
        <IngestExamples :token="secret" />
      </div>

      <footer class="tkm__foot">
        <template v-if="!secret">
          <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
          <UiButton variant="primary" :disabled="!valid || creating.busy.value" @click="create">{{ t('sources.tokenModal.create') }}</UiButton>
        </template>
        <UiButton v-else variant="primary" @click="open = false">{{ t('sources.tokenModal.saved') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.tkm__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.tkm__head h2 {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-size: 17px;
  font-weight: 500;
}

.tkm__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.tkm__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.tkm__body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 20px 24px;
}

.tkm__projects {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
}

.tkm__projects button {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 38px;
  padding: 0 10px;
  border-radius: 10px;
  font-size: 13px;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s;
}

.tkm__projects button.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.tkm__warn {
  padding: 12px 14px;
  border-radius: 12px;
  font-size: 13px;
  background: color-mix(in srgb, var(--status-warn) 12%, transparent);
}

.tkm__secret {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 12px 12px 14px;
  border-radius: 12px;
  color: #e9eaee;
  background: var(--color-ink-black);
}

.tkm__secret code {
  flex: 1;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 13px;
  overflow-wrap: anywhere;
}

.tkm__err {
  font-size: 12.5px;
  color: var(--status-crit);
}

.tkm__muted {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.tkm__muted code {
  font-size: 12px;
}

.tkm__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}
</style>
