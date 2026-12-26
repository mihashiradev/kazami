<script setup>
import { computed, ref, watch } from 'vue'
import { ArrowDown, ArrowUp, X } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction } from '@/composables/useAction'
import { isSlug, slugify, SLUG_MAX } from '@/lib/slug'
import { t } from '@/i18n'

// Status page: a title, an address and checks with names for visitors
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  page: { type: Object, default: null }, // without it, a new one
  checks: { type: Array, required: true },
  save: { type: Function, required: true },
  remove: { type: Function, required: true },
})
const { busy, error, fields, run, clear } = useAction()
const form = ref({ title: '', slug: '', text: '', enabled: true, checks: [] })
const touched = ref(false) // the address was typed by hand, so the title no longer changes it
const sure = ref(false)
const origin = `${window.location.origin}/status/`

watch(open, (v) => {
  if (!v) return
  clear()
  sure.value = false
  touched.value = !!props.page
  const { title = '', slug = '', text = '', enabled = true, checks = [] } = props.page ?? {}
  form.value = { title, slug, text, enabled, checks: checks.map((c) => ({ ...c })) }
}, { immediate: true })
watch(() => form.value.title, (v) => touched.value || (form.value.slug = slugify(v)))

const byId = computed(() => new Map(props.checks.map((c) => [c.id, c])))
const rest = computed(() => props.checks.filter((c) => !form.value.checks.some((x) => x.id === c.id)))
const options = computed(() => [{ value: '', label: t('checks.pages.form.addCheck') }, ...rest.value.map((c) => ({ value: c.id, label: `${c.name} · ${c.project.name}` }))])
const picked = computed({
  get: () => '',
  set: (id) => id && form.value.checks.push({ id, name: byId.value.get(id).name }),
})
function move(i, by) {
  const list = form.value.checks
  ;[list[i], list[i + by]] = [list[i + by], list[i]]
}
const ready = computed(() => form.value.title.trim() && isSlug(form.value.slug) && form.value.checks.length)

async function submit() {
  if (await run(() => props.save(props.page, { ...form.value, title: form.value.title.trim(), text: form.value.text.trim() }))) open.value = false
}
async function drop() {
  if (!sure.value) return void (sure.value = true)
  if (await run(() => props.remove(props.page.id))) open.value = false
}
</script>

<template>
  <UiModal v-model:open="open" :width="600" :max-height="780" :label="t(page ? 'checks.pages.form.title' : 'checks.pages.form.titleNew')">
    <form class="spe" @submit.prevent="ready && submit()">
      <header>
        <h2>{{ t(page ? 'checks.pages.form.title' : 'checks.pages.form.titleNew') }}</h2>
        <button type="button" class="spe__icon" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="spe__body">
        <label class="k-field">
          <span>{{ t('checks.pages.form.name') }}</span>
          <input v-model="form.title" class="k-input" maxlength="100" :placeholder="t('checks.pages.form.namePh')" />
          <small v-if="fields.title" class="is-err">{{ fields.title }}</small>
        </label>
        <label class="k-field">
          <span>{{ t('checks.pages.form.slug') }}</span>
          <span class="spe__slug"><i>{{ origin }}</i><input v-model="form.slug" class="k-input is-mono" :maxlength="SLUG_MAX" spellcheck="false" autocomplete="off" @input="touched = true" /></span>
          <small v-if="fields.slug" class="is-err">{{ fields.slug }}</small>
        </label>
        <label class="k-field">
          <span>{{ t('checks.pages.form.text') }}</span>
          <textarea v-model="form.text" class="k-input" rows="2" maxlength="500" :placeholder="t('checks.pages.form.textPh')" />
          <small v-if="fields.text" class="is-err">{{ fields.text }}</small>
        </label>

        <div class="k-field">
          <span>{{ t('checks.pages.form.checks') }}</span>
          <ul v-if="form.checks.length" class="spe__checks">
            <li v-for="(c, i) in form.checks" :key="c.id">
              <UiStatusDot :status="byId.get(c.id)?.dot ?? 'off'" />
              <input v-model="c.name" class="k-input" maxlength="100" :aria-label="t('checks.pages.form.shownAs')" :title="byId.get(c.id)?.target" :placeholder="byId.get(c.id)?.name" />
              <button type="button" class="spe__icon" :disabled="!i" :aria-label="t('checks.pages.form.up')" @click="move(i, -1)"><ArrowUp :size="15" /></button>
              <button type="button" class="spe__icon" :disabled="i === form.checks.length - 1" :aria-label="t('checks.pages.form.down')" @click="move(i, 1)"><ArrowDown :size="15" /></button>
              <button type="button" class="spe__icon" :aria-label="t('common.delete')" @click="form.checks.splice(i, 1)"><X :size="15" /></button>
            </li>
          </ul>
          <UiSelect v-if="rest.length" v-model="picked" :options="options" />
          <small v-if="fields.checks" class="is-err">{{ fields.checks }}</small>
          <small v-else>{{ t('checks.pages.form.checksHint') }}</small>
        </div>
        <UiSwitch v-model="form.enabled">{{ t(form.enabled ? 'checks.pages.form.enabled' : 'checks.pages.form.disabled') }}</UiSwitch>
        <p v-if="error && !Object.keys(fields).length" class="is-err" role="alert">{{ error }}</p>
      </div>

      <footer>
        <UiButton v-if="page" type="button" variant="quiet" class="spe__delete" :class="{ 'is-err': sure }" :disabled="busy" @click="drop">{{ t(sure ? 'checks.pages.form.removeSure' : 'checks.pages.form.remove') }}</UiButton>
        <UiButton type="button" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton type="submit" variant="primary" :disabled="!ready || busy">{{ t(page ? 'common.save' : 'common.create') }}</UiButton>
      </footer>
    </form>
  </UiModal>
</template>

<style scoped>
.spe {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.spe header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 12px 24px;
}

.spe h2 {
  font-size: 17px;
  font-weight: 500;
}

.spe__icon {
  display: grid;
  flex: none;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.spe__icon:hover:not(:disabled) {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.spe__icon:disabled {
  opacity: 0.35;
}

.spe__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 18px;
  min-height: 0;
  overflow-y: auto;
  padding: 6px 24px 24px;
}

.spe__slug {
  display: flex;
  align-items: center;
  gap: 8px;
}

.spe__slug i {
  max-width: 55%;
  overflow: hidden;
  font-size: 12.5px;
  font-style: normal;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-ash-gray);
}

.spe__slug .k-input {
  flex: 1;
  min-width: 0;
}

.spe__checks {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.spe__checks li {
  display: flex;
  align-items: center;
  gap: 4px;
}

.spe__checks .k-input {
  flex: 1;
  min-width: 0;
  margin: 0 4px 0 8px;
}

.spe footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

.spe__delete {
  margin-right: auto;
}

.spe .is-err {
  font-size: 12.5px;
  color: var(--crit-text);
}
</style>
