<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { ArrowLeftRight, MoreHorizontal, Pencil, Plus, Trash2, LogOut, X } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import CreateOrgModal from '@/components/orgs/CreateOrgModal.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import { useOrganizations } from '@/composables/useOrganizations'
import { ORG_TINTS } from '@/lib/orgs'
import { useAction } from '@/composables/useAction'
import { systemRole } from '@/lib/rbac'
import { normalize } from '@/lib/format'
import { locale, localeTag, t } from '@/i18n'

// Organizations the user belongs to: create, switch,
// rename, change the color, leave or delete
const org = useOrganizations()
const { busy, error, run } = useAction()
org.load().catch((e) => (error.value = e.text ?? String(e)))
const roleName = (o) => (systemRole(o.role)?.name ?? o.roleName).toLowerCase()

const query = ref('')
const createOpen = ref(false)
const highlight = ref(null)

const list = computed(() => {
  const tokens = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return org.orgs.value
    .filter((o) => tokens.every((w) => normalize(o.name).includes(w)))
    .sort((a, b) => (b.id === org.current.value.id) - (a.id === org.current.value.id) || a.name.localeCompare(b.name, localeTag()))
})
const owned = computed(() => org.orgs.value.filter((o) => o.role === 'owner').length)

const hosts = (n) => (n ? t('settings.orgs.hosts', n) : t('settings.orgs.noHosts'))
const people = (n) => t('settings.orgs.people', n)
// "since November 2025": ru and uk need the genitive case, so format with the day and remove it
const since = (ms) => {
  const d = new Date(ms)
  if (locale === 'en') return d.toLocaleDateString(localeTag(), { month: 'long', year: 'numeric' })
  return d.toLocaleDateString(localeTag(), { day: 'numeric', month: 'long', year: 'numeric' }).replace(/^\d+\s/, '').replace(/\s?(г|р)\.$/, '')
}

function flash(id) {
  highlight.value = id
  setTimeout(() => highlight.value === id && (highlight.value = null), 2200)
}
function onCreated(o) {
  query.value = ''
  flash(o.id)
}
async function switchTo(o) {
  if (await run(() => org.select(o))) flash(o.id)
}

// ——— Renaming right in the row ———
const editing = ref(null)
const draft = ref('')
const editInput = ref(null)
async function startRename(o, close) {
  close?.()
  editing.value = o.id
  draft.value = o.name
  await nextTick()
  editInput.value?.[0]?.select()
}
async function saveRename(o) {
  const name = draft.value.trim()
  if (name && name !== o.name && !(await run(() => org.rename(o, name)))) return
  editing.value = null
}

// ——— Leaving: confirmation in the menu ———
const confirmLeave = ref(null)
function leave(o, close) {
  if (confirmLeave.value !== o.id) return (confirmLeave.value = o.id)
  confirmLeave.value = null
  close()
  run(() => org.leave(o))
}

// ——— Deletion: a window where the name is typed ———
const toDelete = ref(null)
const deleteOpen = ref(false)
const typed = ref('')
const typedInput = ref(null)
async function askDelete(o, close) {
  close()
  toDelete.value = o
  typed.value = ''
  error.value = ''
  deleteOpen.value = true
  await nextTick()
  setTimeout(() => typedInput.value?.focus(), 60)
}
const typedOk = computed(() => toDelete.value && typed.value.trim() === toDelete.value.name)
async function confirmDelete() {
  if (!typedOk.value) return
  if (await run(() => org.remove(toDelete.value, typed.value.trim()))) deleteOpen.value = false
}
watch(deleteOpen, (v) => !v && (toDelete.value = null))
</script>

<template>
  <div class="spage">
    <SettingsSection :title="t('settings.nav.orgs')" class="is-full">
      <template #description>
        {{ t('settings.orgs.member', { n: org.orgs.value.length, owned }, org.orgs.value.length) }}
        {{ t('settings.orgs.separate') }}
      </template>
      <template #actions>
        <UiButton v-if="org.canCreate.value" variant="primary" size="sm" @click="createOpen = true"><Plus />{{ t('settings.orgs.create') }}</UiButton>
      </template>

      <UiSearchInput v-if="org.orgs.value.length > 5" v-model="query" :placeholder="t('settings.orgs.find')" class="orgs__search" />

      <p v-if="error && !deleteOpen" class="spage__err" role="alert">{{ error }}</p>
      <TransitionGroup tag="ul" name="orow" class="spage__list orgs">
        <li v-for="o in list" :key="o.id" class="orow" :class="{ 'is-new': highlight === o.id, 'is-current': o.id === org.current.value.id }">
          <UiLetterBadge :name="o.name" :tint="o.tint" size="lg" />

          <div class="orow__main">
            <div v-if="editing === o.id" class="orow__edit">
              <input
                ref="editInput"
                v-model="draft"
                class="k-input"
                maxlength="60"
                :aria-label="t('settings.orgs.nameAria')"
                @keydown.enter="saveRename(o)"
                @keydown.esc="editing = null"
              />
              <UiButton variant="primary" size="sm" :disabled="busy || !draft.trim()" @click="saveRename(o)">{{ t('common.save') }}</UiButton>
              <UiButton variant="quiet" size="sm" icon-only :title="t('common.cancel')" @click="editing = null"><X /></UiButton>
            </div>
            <b v-else>
              {{ o.name }}
              <UiBadge v-if="o.id === org.current.value.id" tone="ok">{{ t('settings.orgs.current') }}</UiBadge>
            </b>
            <small class="tnum">
              <template v-if="o.hosts != null">{{ hosts(o.hosts) }} · </template><template v-if="o.members">{{ people(o.members) }} · </template>{{ t('settings.orgs.youAre', { role: roleName(o) }) }} · {{ t('settings.orgs.since', { date: since(o.createdAt) }) }}
            </small>
          </div>

          <UiButton v-if="o.id !== org.current.value.id" variant="ghost" size="sm" class="orow__switch" :disabled="busy || o.ipAllowed === false" :title="o.ipAllowed === false ? t('settings.orgs.ipClosed') : ''" @click="switchTo(o)">
            <ArrowLeftRight />{{ t('settings.orgs.switch') }}
          </UiButton>
          <span v-else class="orow__switch" />

          <UiPopover :width="240" align="end" @update:open="(v) => !v && (confirmLeave = null)">
            <template #trigger="{ toggle }">
              <UiButton variant="quiet" size="sm" icon-only :title="t('settings.actions')" @click="toggle"><MoreHorizontal /></UiButton>
            </template>
            <template #default="{ close }">
              <div class="omenu">
                <button v-if="o.id !== org.current.value.id" type="button" class="only-narrow" :disabled="o.ipAllowed === false" @click="(switchTo(o), close())">
                  <ArrowLeftRight :size="15" />{{ t('settings.orgs.switch') }}
                </button>
                <template v-if="org.canEdit(o)">
                  <button type="button" @click="startRename(o, close)"><Pencil :size="15" />{{ t('settings.orgs.rename') }}</button>
                  <div class="omenu__tints" role="radiogroup" :aria-label="t('settings.orgs.color')">
                    <span>{{ t('settings.orgs.color') }}</span>
                    <button
                      v-for="tint in ORG_TINTS"
                      :key="tint"
                      type="button"
                      role="radio"
                      :aria-checked="o.tint === tint"
                      class="omenu__tint"
                      :class="{ 'is-on': o.tint === tint }"
                      :title="tint"
                      @click="run(() => org.setTint(o, tint))"
                    >
                      <UiLetterBadge :name="o.name" :tint="tint" size="sm" />
                    </button>
                  </div>
                </template>
                <p v-else class="omenu__note">{{ t('settings.orgs.editNote') }}</p>
                <div class="omenu__sep" />
                <button v-if="org.canLeave(o)" type="button" class="is-danger" @click="leave(o, close)">
                  <LogOut :size="15" />{{ confirmLeave === o.id ? t('settings.orgs.confirmLeave') : t('settings.orgs.leave') }}
                </button>
                <button v-if="org.canDelete(o)" type="button" class="is-danger" @click="askDelete(o, close)">
                  <Trash2 :size="15" />{{ t('settings.orgs.delete') }}
                </button>
                <p v-if="!org.canLeave(o) && !org.canDelete(o)" class="omenu__note">
                  {{ org.orgs.value.length < 2 ? t('settings.orgs.onlyOne') : t('settings.orgs.ownerCantLeave') }}
                </p>
                <p v-else-if="o.role === 'owner'" class="omenu__note">{{ t('settings.orgs.transferToLeave') }}</p>
              </div>
            </template>
          </UiPopover>
        </li>
      </TransitionGroup>
      <p v-if="!list.length" class="spage__muted">{{ t('settings.orgs.notFound') }}</p>
    </SettingsSection>
  </div>

  <CreateOrgModal v-model:open="createOpen" @created="onCreated" />

  <UiModal v-model:open="deleteOpen" :width="460" :label="t('settings.orgs.delete')">
    <div v-if="toDelete" class="del">
      <header class="del__head">
        <UiLetterBadge :name="toDelete.name" :tint="toDelete.tint" size="md" />
        <h2>{{ t('settings.orgs.deleteQuestion', { name: toDelete.name }) }}</h2>
      </header>
      <p>
        {{ toDelete.hosts ? t('settings.orgs.deleteWhatHosts', { hosts: hosts(toDelete.hosts) }, toDelete.hosts) : t('settings.orgs.deleteWhat') }}
        <template v-if="toDelete.members > 1">{{ t('settings.orgs.deleteMembers', { people: people(toDelete.members) }) }}</template>
        {{ t('settings.orgs.irreversible') }}
      </p>
      <label class="k-field">
        <span>{{ t('settings.orgs.typeToConfirm') }}</span>
        <input ref="typedInput" v-model="typed" class="k-input" :placeholder="toDelete.name" @keydown.enter="confirmDelete" />
      </label>
      <p v-if="error" class="spage__err" role="alert">{{ error }}</p>
      <footer class="del__foot">
        <UiButton variant="ghost" @click="deleteOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" class="del__btn" :disabled="busy || !typedOk" @click="confirmDelete"><Trash2 />{{ t('settings.orgs.deleteForever') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.orgs__search {
  max-width: 320px;
}

.orgs {
  overflow: visible;
}

.orow {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 14px;
  padding: 12px 10px 12px 16px;
  transition: background 0.6s;
}

.orow.is-new {
  background: color-mix(in srgb, var(--status-ok) 10%, transparent);
}

.orow__main {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.orow__main b {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  font-weight: 500;
}

.orow__main small {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.orow__edit {
  display: flex;
  align-items: center;
  gap: 6px;
}

.orow__edit .k-input {
  max-width: 320px;
  height: 34px;
  background: var(--surface-card-mist) !important;
}

.orow-enter-active,
.orow-leave-active {
  transition: opacity 0.25s, transform 0.3s var(--ease-out);
}

.orow-enter-from {
  opacity: 0;
  transform: translateY(-6px);
}

.orow-leave-to {
  opacity: 0;
  transform: translateX(16px);
}

.orow-move {
  transition: transform 0.3s var(--ease-out);
}

/* ——— Menu ——— */
.omenu {
  display: flex;
  flex-direction: column;
  padding: 4px;
}

.omenu > button {
  display: flex;
  align-items: center;
  gap: 9px;
  height: 34px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
  transition: background 0.15s;
}

.omenu > button:hover {
  background: var(--hover-bg);
}

.omenu > button.is-danger {
  color: var(--status-crit);
}

.omenu__tints {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 10px;
}

.omenu__tints > span {
  margin-right: auto;
  font-size: 13px;
}

.omenu__tint {
  display: grid;
  place-items: center;
  padding: 2px;
  border-radius: 9px;
  transition: box-shadow 0.15s;
}

.omenu__tint.is-on {
  box-shadow: 0 0 0 1.5px var(--color-ink-black);
}

.omenu__note {
  padding: 6px 10px;
  font-size: 12px;
  line-height: 1.4;
  color: var(--color-slate-gray);
}

.omenu__sep {
  height: 1px;
  margin: 4px 0;
  background: var(--border-hairline);
}

.only-narrow {
  display: none !important;
}

/* ——— Deletion ——— */
.del {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 22px 24px 20px;
}

.del__head {
  display: flex;
  align-items: center;
  gap: 12px;
}

.del__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.del > p {
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--color-slate-gray);
}

.del__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.del__btn:not(:disabled) {
  background: var(--status-crit);
}

@container (max-width: 560px) {
  .orow {
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: 12px;
  }

  .orow__switch {
    display: none;
  }

  .only-narrow {
    display: flex !important;
  }
}
</style>
