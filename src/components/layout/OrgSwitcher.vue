<script setup>
import { ref, computed, watch, nextTick } from 'vue'
import { useRouter } from 'vue-router'
import { ChevronsUpDown, Check, Plus, Settings2 } from 'lucide-vue-next'
import UiPopover from '@/components/ui/UiPopover.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import CreateOrgForm from '@/components/orgs/CreateOrgForm.vue'
import { useAction } from '@/composables/useAction'
import { useOrganizations } from '@/composables/useOrganizations'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

const { orgs, current, canCreate, select } = useOrganizations()
const { error, run } = useAction()
const router = useRouter()

const open = ref(false)
const mode = ref('list') // list | create
const query = ref('')
const active = ref(0)
const searchInput = ref(null)
const createForm = ref(null)

const filtered = computed(() => {
  const q = normalize(query.value.trim())
  return q ? orgs.value.filter((o) => normalize(o.name).includes(q)) : orgs.value
})

watch(query, () => (active.value = 0))

watch(open, async (v) => {
  if (!v) return
  mode.value = 'list'
  query.value = ''
  error.value = ''
  active.value = Math.max(0, orgs.value.findIndex((o) => o.id === current.value.id))
  await nextTick()
  searchInput.value?.focus()
})

async function choose(org) {
  if (org.ipAllowed === false) return
  if (await run(() => select(org))) open.value = false
}

const draftName = ref('')
function startCreate() {
  draftName.value = query.value.trim()
  mode.value = 'create'
}

function manage() {
  open.value = false
  router.push('/settings/orgs')
}

function backToList() {
  mode.value = 'list'
}

// The field of the new mode appears only after the switch animation, so we focus it when it is inserted
function focusMode() {
  nextTick(() => (mode.value === 'create' ? createForm : searchInput).value?.focus())
}

function created() {
  open.value = false
}

function onSearchKey(e) {
  const n = filtered.value.length
  if (e.key === 'ArrowDown' && n) {
    e.preventDefault()
    active.value = (active.value + 1) % n
  } else if (e.key === 'ArrowUp' && n) {
    e.preventDefault()
    active.value = (active.value - 1 + n) % n
  } else if (e.key === 'Enter') {
    e.preventDefault()
    if (n) choose(filtered.value[active.value])
    else if (canCreate.value && query.value.trim()) startCreate()
  }
}

const hostsLabel = (n) => (n ? t('orgs.hosts', n) : t('orgs.noHosts'))
</script>

<template>
  <UiPopover v-model:open="open" :width="272" class="org-switcher">
    <template #trigger="{ toggle }">
      <button
        type="button"
        class="org-trigger"
        :class="{ 'is-open': open }"
        aria-haspopup="dialog"
        :aria-expanded="open"
        @click="toggle"
      >
        <UiLetterBadge :name="current.name" :tint="current.tint" size="sm" />
        <span class="org-trigger__name">{{ current.name }}</span>
        <ChevronsUpDown class="org-trigger__chev" />
      </button>
    </template>

    <Transition name="org-mode" mode="out-in" @enter="focusMode">
      <div v-if="mode === 'list'" key="list" class="org-panel">
        <UiSearchInput
          ref="searchInput"
          v-model="query"
          size="sm"
          :placeholder="t('orgs.find')"
          :aria-label="t('orgs.find')"
          @keydown="onSearchKey"
        />

        <div class="org-panel__label">{{ t('orgs.title') }}</div>
        <ul v-if="filtered.length" class="org-list" role="listbox" :aria-label="t('orgs.title')">
          <li v-for="(o, i) in filtered" :key="o.id">
            <button
              type="button"
              role="option"
              class="org-item"
              :class="{ 'is-active': i === active }"
              :aria-selected="o.id === current.id"
              :disabled="o.ipAllowed === false"
              @click="choose(o)"
              @mouseenter="active = i"
            >
              <UiLetterBadge :name="o.name" :tint="o.tint" size="md" />
              <span class="org-item__text">
                <span class="org-item__name">{{ o.name }}</span>
                <small v-if="o.ipAllowed === false">{{ t('settings.orgs.ipClosed') }}</small>
                <small v-else-if="o.hosts != null">{{ hostsLabel(o.hosts) }}</small>
              </span>
              <Check v-if="o.id === current.id" class="org-item__check" />
            </button>
          </li>
        </ul>
        <p v-else class="org-empty">{{ t('orgs.nothingFound') }}</p>

        <p v-if="error" class="org-empty" role="alert">{{ error }}</p>

        <div class="org-panel__sep" />
        <button v-if="canCreate" type="button" class="org-item org-item--add" @click="startCreate">
          <span class="org-add"><Plus /></span>
          <span class="org-item__name">
            {{ query.trim() && !filtered.length ? t('orgs.createNamed', { name: query.trim() }) : t('orgs.create') }}
          </span>
        </button>
        <button type="button" class="org-item org-item--add" @click="manage">
          <span class="org-add is-plain"><Settings2 /></span>
          <span class="org-item__name">{{ t('orgs.manage') }}</span>
        </button>
      </div>

      <CreateOrgForm v-else key="create" ref="createForm" :initial-name="draftName" @cancel="backToList" @created="created" />
    </Transition>
  </UiPopover>
</template>

<style scoped>
.org-switcher {
  flex: 1;
}

.org-trigger {
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: 100%;
  height: 32px;
  padding: 0 8px 0 6px;
  margin-left: -6px;
  border-radius: 9px;
  transition: background 0.15s;
}

.org-trigger:hover,
.org-trigger.is-open {
  background: var(--hover-bg);
}

.org-trigger__name {
  min-width: 0;
  font-size: 14px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.org-trigger__chev {
  width: 13px;
  height: 13px;
  flex: none;
  color: var(--color-slate-gray);
}

.org-panel {
  display: flex;
  flex-direction: column;
}

.org-panel__label {
  padding: 10px 8px 4px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.org-list {
  max-height: 248px;
  overflow-y: auto;
}

.org-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 40px;
  padding: 6px 8px;
  border-radius: 10px;
  text-align: left;
  transition: background 0.12s;
}

.org-item.is-active,
.org-item--add:hover {
  background: var(--hover-bg);
}

.org-item__text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.org-item__name {
  font-size: 13.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.org-item__text small {
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.org-item__check {
  width: 16px;
  height: 16px;
  flex: none;
}

.org-empty {
  padding: 8px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.org-panel__sep {
  height: 1px;
  margin: 6px 0;
  background: var(--border-hairline);
}

.org-add {
  width: 24px;
  height: 24px;
  display: grid;
  place-items: center;
  flex: none;
  border-radius: 7px;
  border: 1px dashed #c9cacf;
  color: var(--color-slate-gray);
}

.org-add svg {
  width: 14px;
  height: 14px;
}

.org-add.is-plain {
  border: 0;
}

.org-mode-enter-active,
.org-mode-leave-active {
  transition: opacity 0.14s ease, transform 0.18s var(--ease-out);
}

.org-mode-enter-from {
  opacity: 0;
  transform: translateX(8px);
}

.org-mode-leave-to {
  opacity: 0;
  transform: translateX(-8px);
}

.org-item:disabled {
  cursor: default;
  opacity: 0.55;
}
</style>
