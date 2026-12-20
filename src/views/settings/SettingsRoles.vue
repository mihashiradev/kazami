<script setup>
import { computed, nextTick, ref } from 'vue'
import { Eye, Lock, Minus, Pencil, Plus, Trash2 } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useSettings } from '@/composables/useSettings'
import { LEVELS, RESOURCES, levelLabel } from '@/lib/rbac'
import { t } from '@/i18n'

// Roles and rights (RBAC): system roles are immutable, custom ones are built from access levels
// for each section. A click on a cell of a custom role switches: none → view → edit.
const st = useSettings()
const roles = computed(() => st.state.roles)

const NEXT = { none: 'read', read: 'write', write: 'none' }
const ICON = { none: Minus, read: Eye, write: Pencil }
function cycle(role, key) {
  if (role.system) return
  st.setPerm(role, key, NEXT[role.perms[key] ?? 'none'])
}

// ——— New role ———
const creating = ref(false)
const newName = ref('')
const newFrom = ref('viewer')
const nameInput = ref(null)
const nameTaken = computed(() => roles.value.some((r) => r.name.toLowerCase() === newName.value.trim().toLowerCase()))
async function startCreate() {
  creating.value = true
  newName.value = ''
  await nextTick()
  nameInput.value?.focus()
}
const highlight = ref(null)
function create() {
  if (!newName.value.trim() || nameTaken.value) return
  const role = st.createRole({ name: newName.value, from: newFrom.value })
  creating.value = false
  highlight.value = role.id
  setTimeout(() => (highlight.value = null), 2200)
}
const fromOptions = computed(() => roles.value.map((r) => ({ value: r.id, label: t('settings.roles.basedOn', { name: r.name }) })))

const confirmDel = ref(null)
function remove(role) {
  if (confirmDel.value !== role.id) return (confirmDel.value = role.id)
  st.removeRole(role)
  confirmDel.value = null
}
</script>

<template>
  <div class="spage">
    <SettingsSection
      class="is-full"
      :title="t('settings.roles.title')"
      :description="t('settings.roles.description')"
    >
      <template #actions>
        <UiButton v-if="!creating" variant="ghost" size="sm" @click="startCreate"><Plus />{{ t('settings.roles.custom') }}</UiButton>
      </template>

      <Transition name="drop">
        <div v-if="creating" class="newrole">
          <input ref="nameInput" v-model="newName" class="k-input" :placeholder="t('settings.roles.namePlaceholder')" maxlength="32" @keydown.enter="create" @keydown.esc="creating = false" />
          <UiSelect v-model="newFrom" :options="fromOptions" />
          <UiButton variant="primary" size="sm" :disabled="!newName.trim() || nameTaken" @click="create">{{ t('common.create') }}</UiButton>
          <UiButton variant="quiet" size="sm" @click="creating = false">{{ t('common.cancel') }}</UiButton>
          <small v-if="nameTaken" class="spage__err">{{ t('settings.roles.taken') }}</small>
        </div>
      </Transition>

      <ul class="spage__list">
        <li v-for="r in roles" :key="r.id" class="role" :class="{ 'is-new': highlight === r.id }">
          <div class="role__main">
            <b>
              {{ r.name }}
              <UiBadge v-if="r.system" tone="muted"><Lock :size="10" />{{ t('settings.roles.system') }}</UiBadge>
            </b>
            <input v-if="!r.system" v-model="r.description" class="role__desc" :placeholder="t('settings.roles.descriptionPlaceholder')" maxlength="120" />
            <small v-else>{{ r.description }}</small>
          </div>
          <RouterLink to="/settings/users" class="role__users tnum">
            {{ t('settings.roles.people', st.usersWithRole(r.id)) }}
          </RouterLink>
          <UiButton v-if="!r.system" :variant="confirmDel === r.id ? 'ghost' : 'quiet'" size="sm" :icon-only="confirmDel !== r.id" :title="confirmDel === r.id ? '' : t('settings.roles.deleteRole')" class="role__del" @click="remove(r)">
            <Trash2 />
            <template v-if="confirmDel === r.id">{{ st.usersWithRole(r.id) ? t('settings.roles.deleteConfirmUsers') : t('settings.roles.deleteConfirm') }}</template>
          </UiButton>
          <span v-else class="role__del" />
        </li>
      </ul>
    </SettingsSection>

    <SettingsSection class="is-full" :title="t('settings.roles.permsTitle')" :description="t('settings.roles.permsDescription')">
      <div class="matrix-wrap">
        <table class="matrix">
          <thead>
            <tr>
              <th class="matrix__res">{{ t('settings.roles.resource') }}</th>
              <th v-for="r in roles" :key="r.id" :class="{ 'is-custom': !r.system }">{{ r.name }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="res in RESOURCES" :key="res.key">
              <th class="matrix__res">
                <span>{{ res.label }}</span>
                <small>{{ res.hint }}</small>
              </th>
              <td v-for="r in roles" :key="r.id" :class="{ 'is-custom': !r.system }">
                <component
                  :is="r.system ? 'span' : 'button'"
                  :type="r.system ? undefined : 'button'"
                  class="cell"
                  :class="`is-${r.perms[res.key] ?? 'none'}`"
                  :title="t(r.system ? 'settings.roles.cell' : 'settings.roles.cellEditable', { role: r.name, resource: res.label, level: levelLabel(r.perms[res.key] ?? 'none') })"
                  @click="cycle(r, res.key)"
                >
                  <component :is="ICON[r.perms[res.key] ?? 'none']" :size="13" />
                  <span class="cell__text">{{ (r.perms[res.key] ?? 'none') === 'none' ? '' : levelLabel(r.perms[res.key]) }}</span>
                </component>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <ul class="legend">
        <li v-for="l in LEVELS" :key="l.value"><span class="cell" :class="`is-${l.value}`"><component :is="ICON[l.value]" :size="13" /></span>{{ l.label }}</li>
      </ul>
    </SettingsSection>
  </div>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.newrole {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.newrole .k-input {
  flex: 1 1 200px;
  max-width: 280px;
}

.drop-enter-active,
.drop-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.drop-enter-from,
.drop-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

/* ——— Roles ——— */
.role {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(36px, auto);
  align-items: center;
  gap: 14px;
  padding: 12px 12px 12px 16px;
  transition: background 0.6s;
}

.role.is-new {
  background: color-mix(in srgb, var(--status-ok) 10%, transparent);
}

.role__main {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.role__main b {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  font-weight: 500;
}

.role__main b :deep(.ui-badge) {
  gap: 3px;
}

.role__main small,
.role__desc {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.role__desc {
  width: 100%;
  padding: 2px 6px;
  margin-left: -6px;
  border: 0;
  border-radius: 6px;
  outline: none;
  font: inherit;
  font-size: 12.5px;
  background: transparent;
  transition: background 0.15s;
}

.role__desc:hover,
.role__desc:focus {
  background: var(--surface-card-mist);
}

.role__users {
  font-size: 12.5px;
  color: var(--color-slate-gray);
  white-space: nowrap;
}

.role__users:hover {
  color: var(--color-ink-black);
}

.role__del {
  justify-self: end;
}

/* ——— Matrix ——— */
.matrix-wrap {
  overflow-x: auto;
  border-radius: 14px;
  background: var(--color-paper-white);
}

.matrix {
  width: 100%;
  min-width: 720px;
  border-collapse: collapse;
  font-size: 12.5px;
}

.matrix th,
.matrix td {
  padding: 8px 10px;
  border-bottom: 1px solid var(--border-hairline);
  text-align: center;
  vertical-align: middle;
}

.matrix tbody tr:last-child th,
.matrix tbody tr:last-child td {
  border-bottom: 0;
}

.matrix thead th {
  font-weight: 500;
  white-space: nowrap;
  color: var(--color-slate-gray);
}

.matrix thead th.is-custom {
  color: var(--color-ink-black);
}

.matrix td.is-custom {
  background: color-mix(in srgb, var(--series-1) 4%, transparent);
}

.matrix__res {
  position: sticky;
  left: 0;
  z-index: 1;
  width: 230px;
  text-align: left !important;
  background: var(--color-paper-white);
}

.matrix tbody .matrix__res {
  display: table-cell;
  font-weight: 400;
}

.matrix tbody .matrix__res span {
  display: block;
  font-size: 13px;
  color: var(--color-ink-black);
}

.matrix tbody .matrix__res small {
  display: block;
  font-size: 11.5px;
  line-height: 1.35;
  color: var(--color-ash-gray);
}

.cell {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-width: 28px;
  height: 24px;
  padding: 0 8px;
  border-radius: 9999px;
  font-size: 12px;
  white-space: nowrap;
  transition: background 0.15s, color 0.15s, transform 0.15s var(--ease-out);
}

.cell.is-none {
  color: var(--color-smoke-gray);
}

.cell.is-read {
  color: #2f5f9e;
  background: color-mix(in srgb, #2f5f9e 10%, transparent);
}

.cell.is-write {
  color: #2c6a3e;
  background: color-mix(in srgb, var(--status-ok) 16%, transparent);
}

button.cell {
  cursor: pointer;
}

button.cell:hover {
  box-shadow: inset 0 0 0 1px currentColor;
}

button.cell:active {
  transform: scale(0.94);
}

.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.legend li {
  display: flex;
  align-items: center;
  gap: 6px;
}

@container (max-width: 980px) {
  .cell__text {
    display: none;
  }

  .matrix {
    min-width: 560px;
  }

  .matrix__res {
    width: 180px;
  }
}

@container (max-width: 560px) {
  .matrix {
    min-width: 0;
  }

  .matrix__res {
    width: 128px;
  }

  .matrix tbody .matrix__res small {
    display: none;
  }

  .matrix th,
  .matrix td {
    padding: 8px 6px;
  }
}

@container (max-width: 520px) {
  .role {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .role__users {
    grid-column: 1;
    grid-row: 2;
  }

  .role__del {
    grid-row: 1 / 3;
    grid-column: 2;
  }
}
</style>
