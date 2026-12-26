<script setup>
import { computed, ref, watch } from 'vue'
import { Plus, Star, Trash2, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import OptionSelect from './OptionSelect.vue'
import { DASH_COLORS, DASH_ICONS, colorValue } from '@/lib/dashboards/look'
import { VARIABLE_SOURCES } from '@/lib/dashboards/widgets'
import { t } from '@/i18n'

// Dashboard properties: name, description, tags, icon and color, favorite, variables.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  dashboard: { type: Object, default: null }, // null means a new one
  allTags: { type: Array, default: () => [] },
  scopes: { type: Array, required: true }, // where one can be created: null means a shared one
  save: { type: Function, required: true },
})

const form = ref(null)
const tagDraft = ref('')
const error = ref('')
const busy = ref(false)

watch(open, (v) => {
  if (!v) return
  const d = props.dashboard
  form.value = {
    title: d?.title ?? '',
    project: d ? d.project : props.scopes[0]?.value ?? null,
    description: d?.description ?? '',
    tags: [...(d?.tags ?? [])],
    icon: d?.icon ?? 'dashboard',
    color: d?.color ?? 'navy',
    favorite: d?.favorite ?? true,
    variables: JSON.parse(JSON.stringify(d?.variables ?? [])),
  }
  tagDraft.value = ''
  error.value = ''
})

function addTag() {
  const parts = tagDraft.value.split(',').map((s) => s.trim().toLowerCase()).filter(Boolean)
  for (const p of parts) if (!form.value.tags.includes(p)) form.value.tags.push(p)
  tagDraft.value = ''
}
function onTagKey(e) {
  if (e.key === 'Enter' || e.key === ',') {
    e.preventDefault()
    addTag()
  } else if (e.key === 'Backspace' && !tagDraft.value) form.value.tags.pop()
}
const suggestions = computed(() => props.allTags.filter((tag) => !form.value?.tags.includes(tag) && tag.includes(tagDraft.value.toLowerCase())).slice(0, 6))

function addVariable() {
  const used = new Set(form.value.variables.map((v) => v.name))
  const src = VARIABLE_SOURCES.find((s) => !used.has(s.value)) ?? VARIABLE_SOURCES[0]
  form.value.variables.push({ name: src.value, label: src.label, source: src.value, default: src.value === 'host' ? '' : 'all' })
}
function onSource(v) {
  const src = VARIABLE_SOURCES.find((s) => s.value === v.source)
  const label = v.source === 'label'
  v.name = label ? '' : v.source
  v.label = label ? '' : src.label
  v.default = v.source === 'host' || label ? '' : 'all'
  v.labelName = v.match = label ? '' : undefined
}
const DEFAULTS = [
  { value: '', label: t('dashboards.form.firstOption') },
  { value: 'all', label: t('common.all') },
]
const defaultsOf = (v) => (DEFAULTS.some((x) => x.value === v.default) ? DEFAULTS : [...DEFAULTS, { value: v.default, label: v.default }])
/** The variable name follows the label until it is edited */
function onLabel(v, name) {
  if (!v.name || v.name === v.labelName) v.name = name
  v.labelName = name
}
// A project dashboard without write access cannot be moved anywhere
const scopeOptions = computed(() => props.scopes.map((s) => ({ ...s, value: s.value ?? '' })))

const valid = computed(() => form.value?.title.trim())
async function submit() {
  if (!valid.value || busy.value) return
  addTag()
  busy.value = true
  try {
    await props.save({ ...form.value, title: form.value.title.trim() })
    open.value = false
  } catch (e) {
    error.value = e.text ?? String(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <UiModal v-model:open="open" :width="620" :max-height="760" :label="t('dashboards.form.props')">
    <form v-if="form" class="dform" @submit.prevent="submit">
      <header class="dform__head">
        <span class="dform__badge" :style="{ background: colorValue(form.color) }">
          <component :is="DASH_ICONS[form.icon]" :size="18" />
        </span>
        <h2>{{ dashboard ? t('dashboards.form.props') : t('dashboards.newTitle') }}</h2>
        <button type="button" class="dform__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="dform__body">
        <label class="f">
          <span>{{ t('dashboards.form.name') }}</span>
          <input v-model="form.title" class="input" :placeholder="t('dashboards.form.namePh')" autofocus />
        </label>
        <label class="f">
          <span>{{ t('dashboards.form.description') }}</span>
          <input v-model="form.description" class="input" :placeholder="t('dashboards.form.descriptionPh')" />
        </label>

        <label v-if="scopes.length > 1 || form.project" class="f">
          <span>{{ t('dashboards.form.project') }} <small>{{ t('dashboards.form.projectHint') }}</small></span>
          <UiSelect :model-value="form.project ?? ''" :options="scopeOptions" @update:model-value="form.project = $event || null" />
        </label>

        <div class="f">
          <span>{{ t('dashboards.form.tags') }}</span>
          <div class="dform__tags">
            <span v-for="tag in form.tags" :key="tag" class="dform__tag">
              {{ tag }}<button type="button" :aria-label="t('dashboards.form.removeTag', { tag })" @click="form.tags = form.tags.filter((x) => x !== tag)"><X :size="11" /></button>
            </span>
            <input v-model="tagDraft" :placeholder="t('dashboards.form.tagPh')" @keydown="onTagKey" @blur="addTag" />
          </div>
          <div v-if="suggestions.length" class="dform__suggest">
            <button v-for="tag in suggestions" :key="tag" type="button" @mousedown.prevent="form.tags.push(tag)">+ {{ tag }}</button>
          </div>
        </div>

        <div class="f">
          <span>{{ t('dashboards.form.icon') }}</span>
          <div class="dform__icons">
            <button
              v-for="(icon, key) in DASH_ICONS"
              :key="key"
              type="button"
              :class="{ 'is-on': form.icon === key }"
              :style="form.icon === key ? { color: colorValue(form.color) } : null"
              :aria-label="key"
              @click="form.icon = key"
            >
              <component :is="icon" :size="17" />
            </button>
          </div>
        </div>

        <div class="f">
          <span>{{ t('dashboards.form.color') }}</span>
          <div class="dform__colors">
            <button
              v-for="c in DASH_COLORS"
              :key="c.key"
              type="button"
              :class="{ 'is-on': form.color === c.key }"
              :style="{ background: c.value }"
              :title="c.label"
              :aria-label="c.label"
              @click="form.color = c.key"
            />
          </div>
        </div>

        <button type="button" class="dform__fav" :aria-pressed="form.favorite" @click="form.favorite = !form.favorite">
          <Star :size="16" />
          {{ form.favorite ? t('dashboards.form.inFavorites') : t('dashboards.form.addFavorite') }}
        </button>

        <div class="f">
          <span>{{ t('dashboards.form.variables') }} <small>{{ t('dashboards.form.variablesHint') }} <code>host=~"$host"</code></small></span>
          <div v-for="(v, i) in form.variables" :key="i" class="dform__var">
            <UiSelect v-model="v.source" :options="VARIABLE_SOURCES" size="sm" @update:model-value="onSource(v)" />
            <input v-model="v.name" class="input sm mono" :placeholder="t('dashboards.form.varName')" spellcheck="false" />
            <UiSelect v-if="v.source === 'label'" v-model="v.default" :options="defaultsOf(v)" size="sm" />
            <OptionSelect v-else :key="v.source" v-model="v.default" :kind="v.source" :before="DEFAULTS" size="sm" />
            <button type="button" class="dform__icon" :aria-label="t('dashboards.form.removeVar')" @click="form.variables.splice(i, 1)"><Trash2 :size="14" /></button>
            <div v-if="v.source === 'label'" class="dform__from">
              <input :value="v.labelName" class="input sm mono" :placeholder="t('dashboards.form.varLabel')" spellcheck="false" @input="onLabel(v, $event.target.value.trim())" />
              <input v-model="v.match" class="input sm mono" :placeholder="t('dashboards.form.varMatch')" spellcheck="false" />
            </div>
          </div>
          <button type="button" class="dform__add" @click="addVariable"><Plus :size="14" />{{ t('dashboards.form.addVar') }}</button>
        </div>
      </div>

      <footer class="dform__foot">
        <p v-if="error" class="dform__error" role="alert">{{ error }}</p>
        <UiButton variant="ghost" type="button" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="!valid || busy" @click="submit">{{ dashboard ? t('common.save') : t('dashboards.form.create') }}</UiButton>
      </footer>
    </form>
  </UiModal>
</template>

<style scoped>
.dform {
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.dform__head {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 18px 20px 12px 24px;
}

.dform__head h2 {
  flex: 1;
  font-size: 17px;
  font-weight: 500;
}

.dform__badge {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: #fff;
}

.dform__x,
.dform__icon {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.dform__x:hover,
.dform__icon:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.dform__body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-height: 0;
  overflow-y: auto;
  padding: 8px 24px 20px;
}

.f {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.f > span {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.f small {
  color: var(--color-ash-gray);
}

.f code,
.mono {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
}

.input {
  width: 100%;
  height: 36px;
  padding: 0 12px;
  border: 0;
  border-radius: 10px;
  outline: none;
  font: inherit;
  font-size: 13.5px;
  background: var(--surface-card-mist);
}

.input:focus {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.input.sm {
  height: 30px;
  font-size: 12.5px;
}

.dform__tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-height: 36px;
  padding: 4px 8px;
  border-radius: 10px;
  background: var(--surface-card-mist);
}

.dform__tags input {
  flex: 1;
  min-width: 120px;
  height: 26px;
  border: 0;
  outline: none;
  font: inherit;
  font-size: 13px;
  background: none;
}

.dform__tag {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 24px;
  padding: 0 4px 0 9px;
  border-radius: 7px;
  font-size: 12px;
  background: var(--color-paper-white);
}

.dform__tag button {
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: 5px;
  color: var(--color-ash-gray);
}

.dform__tag button:hover {
  color: var(--color-ink-black);
}

.dform__suggest {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.dform__suggest button {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.dform__suggest button:hover {
  color: var(--color-ink-black);
}

.dform__icons {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(36px, 1fr));
  gap: 4px;
}

.dform__icons button {
  display: grid;
  place-items: center;
  height: 36px;
  border-radius: 9px;
  color: var(--color-slate-gray);
  transition: background 0.12s, box-shadow 0.12s;
}

.dform__icons button:hover {
  background: var(--hover-bg);
}

.dform__icons button.is-on {
  background: var(--active-bg);
  box-shadow: inset 0 0 0 1.5px currentColor;
}

.dform__colors {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.dform__colors button {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  box-shadow: 0 0 0 2px var(--color-paper-white);
}

.dform__colors button.is-on {
  box-shadow: 0 0 0 2px var(--color-paper-white), 0 0 0 4px var(--color-ink-black);
}

.dform__fav {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 8px;
  align-self: flex-start;
  height: 32px;
  padding: 0 12px;
  border-radius: 9999px;
  font-size: 13px;
  color: var(--color-slate-gray);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.dform__fav[aria-pressed='true'] {
  color: var(--warn-text);
  background: rgb(212 137 42 / 0.12);
  box-shadow: none;
}

.dform__fav[aria-pressed='true'] svg {
  fill: #e0a43a;
  color: #e0a43a;
}

.dform__var {
  display: grid;
  grid-template-columns: 140px minmax(0, 1fr) 160px 32px;
  gap: 8px;
  align-items: center;
}

.dform__from {
  display: grid;
  grid-column: 1 / -2;
  grid-template-columns: 140px minmax(0, 1fr);
  gap: 8px;
  margin-bottom: 6px;
}

.dform__add {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  align-self: flex-start;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.dform__add:hover {
  color: var(--color-ink-black);
}

.dform__error {
  flex: 1;
  align-self: center;
  font-size: 13px;
  color: var(--status-crit);
}

.dform__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

@media (max-width: 559.98px) {
  .dform__var {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 32px;
  }

  .dform__var > :nth-child(2) {
    display: none;
  }
}
</style>
