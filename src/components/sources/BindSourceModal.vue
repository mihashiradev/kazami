<script setup>
import { computed, ref, watch } from 'vue'
import { Check, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiTagsInput from '@/components/ui/UiTagsInput.vue'
import KindBadge from './KindBadge.vue'
import { useSources } from '@backend/sources'
import { useAction } from '@/composables/useAction'
import { t } from '@/i18n'
import { richText, seriesCount } from '@/lib/sources'

// Binding a source to a project: after that alerts, dashboards
// and project rights work on its data. You can also give it a clear name and tags.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ source: { type: Object, default: null } })

const src = useSources()
const { busy, error, run } = useAction()
const draft = ref(null)
const PROJECTS = computed(() => src.targets.value)

// Project suggestion based on resource attributes
function guessProject(s) {
  if (s.project) return s.project
  const env = String(s.resource?.['deployment.environment'] ?? s.resource?.['deployment.environment.name'] ?? s.tags.find((tag) => tag.startsWith('env:'))?.slice(4) ?? '').toLowerCase()
  const word = /prod/.test(env) ? 'prod' : /stag/.test(env) ? 'stag' : /dev|test/.test(env) ? 'dev' : env
  const found = word && PROJECTS.value.find((p) => p.id.toLowerCase().includes(word) || p.name.toLowerCase().includes(word))
  return found?.id ?? null
}
// Name suggestion: namespace/service/host is clearer than "otel-collector"
const nameHints = computed(() => {
  const s = props.source
  if (!s) return []
  const r = s.resource
  return [...new Set([r['service.namespace'] && `${r['service.namespace']}-${r['deployment.environment'] ?? 'otel'}`, r['host.name'], r.instance?.split(':')[0], s.name].filter(Boolean))].slice(0, 3)
})

watch(
  open,
  (v) => {
    if (!v || !props.source) return
    error.value = ''
    draft.value = { project: guessProject(props.source), name: props.source.name, tags: [...props.source.tags] }
  },
  { immediate: true },
)

const valid = computed(() => draft.value?.project && draft.value.name.trim())
async function save() {
  if (!valid.value) return
  const d = draft.value
  if (await run(() => src.bind(props.source.id, { project: d.project, name: d.name.trim(), tags: d.tags }))) open.value = false
}
</script>

<template>
  <UiModal v-model:open="open" :width="600" :max-height="760" :label="t('sources.bind.label')">
    <div v-if="draft && source" class="bind">
      <header class="bind__head">
        <div>
          <h2>{{ source.project ? t('sources.bind.titleEdit') : t('sources.bind.titleBind') }}</h2>
          <p>
            <KindBadge :kind="source.kind" :transport="source.transport" />
            <span class="tnum">{{ source.addr }}</span> · {{ seriesCount(source.series) }}
          </p>
        </div>
        <button type="button" class="bind__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="bind__body">
        <p v-if="!source.project" class="bind__why">
          {{ t('sources.bind.why') }}
        </p>
        <p v-else class="bind__why">{{ t('sources.bind.moveWhy') }}</p>

        <div class="k-field">
          <span>{{ t('sources.bind.project') }}</span>
          <div class="bind__projects">
            <button v-for="p in PROJECTS" :key="p.id" type="button" :class="{ 'is-on': draft.project === p.id }" @click="draft.project = p.id">
              <UiLetterBadge :letter="p.letter" :tint="p.tint" size="sm" />
              {{ p.name }}
              <Check v-if="draft.project === p.id" :size="15" class="bind__check" />
            </button>
          </div>
        </div>

        <label class="k-field">
          <span><template v-for="(part, i) in richText('sources.bind.name', { label: 'source' })" :key="i"><code v-if="part.code">{{ part.code }}</code><template v-else>{{ part.text }}</template></template></span>
          <input v-model="draft.name" class="k-input" />
          <span v-if="nameHints.length" class="bind__hints">
            {{ t('sources.bind.hints') }}
            <button v-for="h in nameHints" :key="h" type="button" @click="draft.name = h">{{ h }}</button>
          </span>
        </label>

        <div class="k-field">
          <span>{{ t('sources.bind.tags') }}</span>
          <UiTagsInput v-model="draft.tags" />
        </div>

        <div class="bind__attrs">
          <span>{{ t('sources.bind.attrs') }}</span>
          <dl>
            <template v-for="(v, k) in source.resource" :key="k">
              <dt>{{ k }}</dt>
              <dd>{{ v }}</dd>
            </template>
          </dl>
        </div>
      </div>

      <footer class="bind__foot">
        <p v-if="error" class="bind__err" role="alert">{{ error }}</p>
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="!valid || busy" @click="save">{{ source.project ? t('common.save') : t('sources.bind.submit') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.bind {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.bind__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.bind__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.bind__head p {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 6px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.bind__x {
  display: grid;
  place-items: center;
  flex: none;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.bind__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.bind__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 18px;
  min-height: 0;
  overflow-y: auto;
  padding: 20px 24px;
}

.bind__why {
  padding: 12px 14px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-ink-soft);
  background: color-mix(in srgb, var(--status-warn) 10%, transparent);
}

.bind__projects {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
}

.bind__projects button {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 42px;
  padding: 0 10px;
  border-radius: 11px;
  font-size: 13.5px;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s, background 0.15s;
}

.bind__projects button:hover {
  background: var(--active-bg);
}

.bind__projects button.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.bind__check {
  margin-left: auto;
}

.k-field code {
  font-size: 11.5px;
}

.bind__hints {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.bind__hints button {
  height: 22px;
  padding: 0 8px;
  border-radius: 9999px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
  color: var(--color-ink-soft);
  background: var(--surface-card-mist);
}

.bind__hints button:hover {
  background: var(--active-bg);
}

.bind__attrs {
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.bind__attrs dl {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 4px 14px;
  margin: 0;
  padding: 12px 14px;
  border-radius: 12px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
  background: var(--color-fog-white);
}

.bind__attrs dt {
  color: var(--color-ash-gray);
}

.bind__attrs dd {
  margin: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-ink-black);
}

.bind__err {
  flex: 1;
  align-self: center;
  font-size: 12.5px;
  color: var(--status-crit);
}

.bind__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

@media (max-width: 559.98px) {
  .bind__projects {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
