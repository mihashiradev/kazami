<script setup>
import { computed, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import AccessFields from '@/components/services/AccessFields.vue'
import ScrapeFields from './ScrapeFields.vue'
import { useSources } from '@backend/sources'
import { useAction } from '@/composables/useAction'
import { scrapeBody, scrapeFormOf, scrapeValid } from '@/lib/exporters'
import { accessBody, accessOf, accessValid } from '@/lib/types'
import { t } from '@/i18n'

// Who scrapes the source and how. An address set by container labels is not changed here, only the interval.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ source: { type: Object, default: null } })

const src = useSources()
const { busy, error, fields, run, clear } = useAction()
const form = ref(null)
const typed = computed(() => !!props.source?.scrape?.type)
const valid = computed(() => (typed.value ? accessValid(form.value) : scrapeValid(form.value)))
const bodyOf = () => (typed.value ? accessBody(form.value, { host: props.source.via[0], container: props.source.scrape.container }) : scrapeBody(form.value))
const labeled = computed(() => !!props.source?.scrape?.labeled)
watch(
  open,
  (v) => {
    if (!v || !props.source?.scrape) return
    clear()
    form.value = typed.value ? accessOf(props.source) : scrapeFormOf(props.source)
  },
  { immediate: true },
)
async function save() {
  if (await run(() => src.update(props.source.id, { scrape: bodyOf() }))) open.value = false
}
</script>

<template>
  <UiModal v-model:open="open" :width="680" :max-height="760" :label="t('sources.scrape.title')">
    <div v-if="form" class="smodal">
      <header>
        <h2>{{ t('sources.scrape.title') }}</h2>
        <button type="button" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>
      <div class="smodal__body">
        <template v-if="labeled || typed">
          <p v-if="labeled" class="smodal__note">{{ t('sources.scrape.labeledHint') }}</p>
          <AccessFields v-else v-model:form="form" expand :fields="fields" :saved="!!source.scrape.hasSecret" />
          <div class="k-field smodal__every">
            <span>{{ t('sources.wizard.scrapeEvery') }}</span>
            <UiSegmented
              v-model="form.interval"
              :options="[
                { value: 15, label: t('sources.units.sec', { n: 15 }) },
                { value: 30, label: t('sources.units.sec', { n: 30 }) },
                { value: 60, label: t('format.min', { n: 1 }) },
              ]"
              size="sm"
              :label="t('sources.wizard.interval')"
            />
          </div>
        </template>
        <ScrapeFields v-else v-model:form="form" :fields="fields" :saved="!!source.scrape.hasSecret" />
        <p v-if="error && !Object.keys(fields).length" class="smodal__err" role="alert">{{ error }}</p>
      </div>
      <footer>
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="busy || !valid" @click="save">{{ t('common.save') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.smodal {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 12px 24px;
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

.smodal__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 18px;
  min-height: 0;
  overflow-y: auto;
  padding: 8px 24px 24px;
}

.smodal__note {
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.smodal__every {
  align-items: flex-start;
}

.smodal__err {
  font-size: 12.5px;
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
