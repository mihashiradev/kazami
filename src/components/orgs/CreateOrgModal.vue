<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { Building2, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useOrganizations } from '@/composables/useOrganizations'
import { ORG_TINTS } from '@/lib/orgs'
import { SLUG_MAX, slugify } from '@/lib/slug'
import { useSettings } from '@/composables/useSettings'
import { t } from '@/i18n'

// Creating an organization from the settings: name and address, color, what to start with,
// whom to invite to the team. The switcher on the left has a short form, here the full one.
const open = defineModel('open', { type: Boolean, default: false })
const emit = defineEmits(['created'])
const orgs = useOrganizations()
const st = useSettings()

const name = ref('')
const slug = ref('')
const slugTouched = ref(false)
const tint = ref('blue')
const start = ref('empty')
const copyFrom = ref(null)
const invites = ref('')
const switchTo = ref(true)
const tried = ref(false)
const nameInput = ref(null)

watch(open, async (v) => {
  if (!v) return
  name.value = ''
  slug.value = ''
  slugTouched.value = false
  tint.value = ORG_TINTS[orgs.orgs.value.length % ORG_TINTS.length]
  start.value = 'empty'
  copyFrom.value = orgs.current.value.id
  invites.value = ''
  switchTo.value = true
  tried.value = false
  await nextTick()
  setTimeout(() => nameInput.value?.focus(), 60)
})

// The address is filled in from the name until it is edited by hand
watch(name, (v) => !slugTouched.value && (slug.value = slugify(v)))
function onSlug(e) {
  slugTouched.value = true
  slug.value = e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, '')
}

const host = computed(() => st.state.org.publicUrl.replace(/^https?:\/\//, '').replace(/\/$/, ''))
const nameError = computed(() => {
  const n = name.value.trim()
  if (!n) return t('orgs.err.nameEmpty')
  if (orgs.orgs.value.some((o) => o.name.toLowerCase() === n.toLowerCase())) return t('orgs.err.nameTaken')
  return ''
})
const slugError = computed(() => {
  if (!slug.value) return t('orgs.err.slugEmpty')
  if (slug.value.length < 2) return t('orgs.err.slugShort')
  if (/^-|-$/.test(slug.value)) return t('orgs.err.slugDash')
  if (orgs.slugTaken(slug.value)) return t('orgs.err.slugTaken')
  return ''
})

const startOptions = [
  { value: 'empty', label: t('orgs.modal.startEmpty') },
  { value: 'copy', label: t('orgs.modal.startCopy') },
]
const copyOptions = computed(() => orgs.orgs.value.filter((o) => ['owner', 'admin'].includes(o.role)).map((o) => ({ value: o.id, label: o.name })))

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const emails = computed(() => [...new Set(invites.value.split(/[\s,;]+/).map((x) => x.trim().toLowerCase()).filter(Boolean))])
const badEmails = computed(() => emails.value.filter((e) => !EMAIL.test(e)))

const valid = computed(() => !nameError.value && !slugError.value && !badEmails.value.length)

function submit() {
  tried.value = true
  if (!valid.value) return
  const org = orgs.create(name.value, {
    switchTo: switchTo.value,
    tint: tint.value,
    slug: slug.value,
    members: 1 + emails.value.length,
    copiedFrom: start.value === 'copy' ? copyFrom.value : null,
  })
  if (!org) return
  if (switchTo.value) st.state.org.name = org.name
  open.value = false
  emit('created', org)
}
</script>

<template>
  <UiModal v-model:open="open" :width="560" :max-height="780" :label="t('orgs.new')">
    <div class="corg">
      <header class="corg__head">
        <h2><Building2 :size="18" />{{ t('orgs.new') }}</h2>
        <button type="button" class="corg__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="corg__body">
        <!-- How it will look in the switcher -->
        <div class="corg__preview">
          <UiLetterBadge :name="name.trim() || '?'" :tint="tint" size="lg" />
          <span>
            <b>{{ name.trim() || t('orgs.namePlaceholder') }}</b>
            <small class="tnum">{{ host }}/o/{{ slug || 'adres' }}</small>
          </span>
        </div>

        <label class="k-field">
          <span>{{ t('orgs.modal.name') }}</span>
          <input ref="nameInput" v-model="name" class="k-input" maxlength="40" :placeholder="t('orgs.modal.nameExample')" @keydown.enter="submit" />
          <small v-if="tried && nameError" class="corg__err">{{ nameError }}</small>
        </label>

        <label class="k-field">
          <span>{{ t('orgs.modal.slug') }}</span>
          <span class="corg__slug">
            <span class="corg__prefix">{{ host }}/o/</span>
            <input :value="slug" class="corg__slug-input" :maxlength="SLUG_MAX" spellcheck="false" @input="onSlug" @keydown.enter="submit" />
          </span>
          <small v-if="(tried || slugTouched) && slugError" class="corg__err">{{ slugError }}</small>
        </label>

        <div class="k-field">
          <span>{{ t('orgs.modal.color') }}</span>
          <div class="corg__tints" role="radiogroup" :aria-label="t('orgs.modal.colorLabel')">
            <button
              v-for="tn in ORG_TINTS"
              :key="tn"
              type="button"
              role="radio"
              :aria-checked="tint === tn"
              class="corg__tint"
              :class="{ 'is-on': tint === tn }"
              @click="tint = tn"
            >
              <UiLetterBadge :name="name.trim() || '?'" :tint="tn" size="md" />
            </button>
          </div>
        </div>

        <div class="k-field">
          <span>{{ t('orgs.modal.start') }}</span>
          <UiSegmented v-model="start" :options="startOptions" size="sm" :label="t('orgs.modal.start')" />
          <div v-if="start === 'copy'" class="corg__copy">
            <UiSelect v-model="copyFrom" :options="copyOptions" />
            <small>{{ t('orgs.modal.copyHint') }}</small>
          </div>
          <small v-else>{{ t('orgs.modal.emptyHint') }}</small>
        </div>

        <label class="k-field">
          <span>{{ t('orgs.modal.invite') }}</span>
          <textarea v-model="invites" class="k-input" rows="2" :placeholder="t('orgs.modal.invitePlaceholder')" />
          <small v-if="badEmails.length" class="corg__err">{{ t('orgs.modal.badEmails', { list: badEmails.join(', ') }) }}</small>
          <small v-else-if="emails.length">
            {{ t('orgs.modal.invitesSent', emails.length) }}
          </small>
        </label>

        <UiSwitch v-model="switchTo">{{ t('orgs.modal.switchTo') }}</UiSwitch>
      </div>

      <footer class="corg__foot">
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="tried && !valid" @click="submit">{{ t('orgs.create') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.corg__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.corg__head h2 {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-size: 17px;
  font-weight: 500;
}

.corg__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.corg__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.corg__body {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 20px 24px;
}

.corg__preview {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 14px 16px;
  border-radius: 14px;
  background: var(--surface-card-mist);
}

.corg__preview > span {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.corg__preview b {
  overflow: hidden;
  font-size: 15px;
  font-weight: 500;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.corg__preview small {
  overflow: hidden;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.corg__err {
  color: var(--status-crit) !important;
}

.corg__slug {
  display: flex !important;
  align-items: center;
  height: 40px;
  padding: 0 12px;
  overflow: hidden;
  border-radius: 10px;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s;
}

.corg__slug:focus-within {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.corg__prefix {
  flex: none;
  max-width: 55%;
  overflow: hidden;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 13px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-ash-gray) !important;
}

.corg__slug-input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 13px;
  background: transparent;
}

.corg__tints {
  display: flex;
  gap: 8px;
}

.corg__tint {
  display: grid;
  place-items: center;
  padding: 3px;
  border-radius: 12px;
  transition: box-shadow 0.15s;
}

.corg__tint.is-on {
  box-shadow: 0 0 0 1.5px var(--color-ink-black);
}

.corg__copy {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.corg__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 14px 24px 20px;
}

@media (max-width: 520px) {
  .corg__body {
    padding: 18px;
  }

  .corg__foot {
    padding: 12px 18px 18px;
  }
}
</style>
