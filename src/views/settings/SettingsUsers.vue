<script setup>
import { computed, ref } from 'vue'
import { Ban, KeyRound, LogIn, MailPlus, MoreHorizontal, RotateCcw, ShieldCheck, ShieldOff, Trash2, UserPlus } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import InviteResults from '@/components/settings/InviteResults.vue'
import InviteUserModal from '@/components/settings/InviteUserModal.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useMembers } from '@backend/members'
import { useAction, useLoad } from '@/composables/useAction'
import { useAuth } from '@/composables/useAuth'
import { avatarColor, initials } from '@/lib/people'
import { normalize, timeAgo } from '@/lib/format'
import { localeTag, t } from '@/i18n'

// Organization users: role, projects, sign-in method, second factor, activity
const st = useMembers()
const auth = useAuth()
const { ready, failed } = useLoad(st.load)
const { busy, error, run } = useAction()

const query = ref('')
const status = ref('all')
const inviteOpen = ref(false)
const confirmRemove = ref(null)

const users = computed(() => st.state.users)
const count = (s) => users.value.filter((u) => u.status === s).length
const statusOptions = computed(() => [
  { value: 'all', label: t('settings.users.filterAll', { n: users.value.length }) },
  { value: 'active', label: t('settings.users.filterActive', { n: count('active') }) },
  ...(count('invited') ? [{ value: 'invited', label: t('settings.users.filterInvited', { n: count('invited') }) }] : []),
  ...(count('disabled') ? [{ value: 'disabled', label: t('settings.users.filterDisabled', { n: count('disabled') }) }] : []),
])
const roleOptions = computed(() => st.giveable.value.map((r) => ({ value: r.id, label: r.name })))

const RANK = { active: 0, invited: 1, disabled: 2 }
const roleRank = (id) => ['owner', 'admin'].indexOf(id) + 1 || 3
const shown = computed(() => {
  const tokens = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return users.value
    .filter((u) => status.value === 'all' || u.status === status.value)
    .filter((u) => tokens.every((w) => normalize(`${u.name} ${u.email} ${st.roleName(u.role)}`).includes(w)))
    .sort((a, b) => RANK[a.status] - RANK[b.status] || roleRank(a.role) - roleRank(b.role) || a.name.localeCompare(b.name, localeTag()))
})

const seen = (u) => {
  if (u.status === 'invited') return t('settings.users.invitedAgo', { ago: ago(u.invitedAt) }) + (u.invitedBy ? ` · ${u.invitedBy}` : '')
  if (u.status === 'disabled') return t('settings.users.disabledAgo', { ago: ago(u.disabledAt) })
  if (u.lastMin == null) return t('settings.users.neverSignedIn')
  if (u.lastMin < 5) return t('settings.users.online')
  return timeAgo(u.lastMin)
}
const ago = (ms) => {
  const d = Math.round((Date.now() - ms) / 86400000)
  return d < 1 ? t('settings.today') : d === 1 ? t('settings.yesterday') : t('settings.daysAgo', { n: d })
}

const noMfa = computed(() => users.value.filter((u) => u.status === 'active' && !u.mfa && u.auth === 'password').length)

/** Menu item: close the menu and run */
function act(close, action) {
  close()
  return run(action)
}
function remove(u, close) {
  if (confirmRemove.value !== u.id) return (confirmRemove.value = u.id)
  confirmRemove.value = null
  act(close, () => st.remove(u))
}

// A refusal returns the list to the previous role
const attempt = ref(0)
async function setRole(u, role) {
  if (!(await run(() => st.setRole(u, role)))) attempt.value++
}

// The email did not go out again: show the link
const links = ref([])
const linksOpen = ref(false)
async function resend(u, close) {
  const items = await act(close, () => st.resend(u))
  links.value = (items ?? []).filter((i) => !i.sent)
  linksOpen.value = links.value.length > 0
}
</script>

<template>
  <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
  <div v-else-if="ready" class="spage">
    <SettingsSection :title="t('settings.nav.users')" class="is-full">
      <template #description>
        {{ t('settings.users.count', users.length) }}
        <template v-if="st.state.sso.enabled && st.state.sso.jit">{{ t('settings.users.jitNote') }}</template>
      </template>
      <template #actions>
        <UiButton v-if="st.canEdit.value" variant="primary" size="sm" @click="inviteOpen = true"><UserPlus />{{ t('settings.users.invite') }}</UiButton>
      </template>

      <div class="users__bar">
        <UiSearchInput v-model="query" :placeholder="t('settings.users.searchPlaceholder')" class="users__search" />
        <UiSegmented v-model="status" :options="statusOptions" size="sm" :label="t('settings.users.statusAria')" />
      </div>

      <p v-if="error" class="spage__err" role="alert">{{ error }}</p>
      <p v-if="noMfa" class="users__hint">
        <ShieldOff :size="14" />
        {{ t('settings.users.noMfa', noMfa) }}
        <RouterLink v-if="auth.allowed('org', 'write')" to="/settings/security">{{ t('settings.users.require2fa') }}</RouterLink>
      </p>

      <ul class="spage__list users">
        <li v-for="u in shown" :key="u.id" class="urow" :class="`is-${u.status}`">
          <span class="urow__av" :style="{ background: u.status === 'active' ? avatarColor(u.email) : undefined }">{{ initials(u.name) }}</span>
          <span class="urow__who">
            <b>
              {{ u.name }}
              <UiBadge v-if="u.status === 'invited'" tone="warn">{{ t('settings.users.invited') }}</UiBadge>
              <UiBadge v-else-if="u.status === 'disabled'" tone="muted">{{ t('settings.users.disabled') }}</UiBadge>
            </b>
            <small>{{ u.email }} · {{ seen(u) }}</small>
          </span>

          <span class="urow__projects">
            <UiLetterBadge v-for="p in st.projectsOf(u)" :key="p.id" :letter="p.letter" :tint="p.tint" size="sm" :title="p.name" />
          </span>

          <span class="urow__auth" :title="u.auth === 'sso' ? t('settings.users.viaSso') : t('settings.users.viaPassword')">
            <LogIn v-if="u.auth === 'sso'" :size="14" />
            <KeyRound v-else :size="14" />
            {{ u.auth === 'sso' ? 'SSO' : t('settings.users.password') }}
            <ShieldCheck v-if="u.mfa" :size="14" class="urow__mfa" :title="t('settings.users.mfaOn')" />
            <ShieldOff v-else-if="u.auth === 'password' && u.status === 'active'" :size="14" :class="st.needsMfa(u) ? 'urow__nomfa is-crit' : 'urow__nomfa'" :title="t('settings.users.mfaOff')" />
          </span>

          <span class="urow__role">
            <UiSelect v-if="st.canEdit.value && st.canSetRole(u)" :key="attempt" :model-value="u.role" :options="roleOptions" size="sm" :disabled="busy" @update:model-value="(v) => setRole(u, v)" />
            <span v-else class="urow__fixed" :title="st.isLastOwner(u) ? t('settings.users.lastOwner') : ''">{{ st.roleName(u.role) }}</span>
          </span>

          <UiPopover v-if="st.canEdit.value" :width="230" align="end" @update:open="(v) => !v && (confirmRemove = null)">
            <template #trigger="{ toggle }">
              <UiButton variant="quiet" size="sm" icon-only :title="t('settings.actions')" :disabled="busy || st.isSelf(u) || !st.canManage(u)" @click="toggle"><MoreHorizontal /></UiButton>
            </template>
            <template #default="{ close }">
              <div class="umenu">
                <button v-if="u.status === 'invited'" type="button" @click="resend(u, close)"><MailPlus :size="15" />{{ t('settings.users.resend') }}</button>
                <button v-if="u.status === 'active' && u.mfa" type="button" @click="act(close, () => st.resetMfa(u))"><RotateCcw :size="15" />{{ t('settings.users.resetMfa') }}</button>
                <button v-if="u.status === 'active'" type="button" @click="act(close, () => st.setStatus(u, 'disabled'))"><Ban :size="15" />{{ t('settings.users.disable') }}</button>
                <button v-if="u.status === 'disabled'" type="button" @click="act(close, () => st.setStatus(u, 'active'))"><RotateCcw :size="15" />{{ t('settings.users.enable') }}</button>
                <button type="button" class="is-danger" @click="remove(u, close)">
                  <Trash2 :size="15" />{{ confirmRemove === u.id ? t('settings.users.confirmRemove') : u.status === 'invited' ? t('settings.users.revokeInvite') : t('settings.users.removeFromOrg') }}
                </button>
              </div>
            </template>
          </UiPopover>
        </li>
        <li v-if="!shown.length" class="users__none">{{ t('settings.users.nobody') }}</li>
      </ul>
    </SettingsSection>
  </div>

  <InviteUserModal v-model:open="inviteOpen" />
  <UiModal v-model:open="linksOpen" :width="520" :label="t('settings.users.resend')">
    <div class="users__links">
      <InviteResults :items="links" />
      <UiButton variant="primary" @click="linksOpen = false">{{ t('common.done') }}</UiButton>
    </div>
  </UiModal>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.users__links {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 16px;
  padding: 24px;
}

.users__links > :first-child {
  align-self: stretch;
}

.users__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
}

.users__search {
  flex: 1 1 220px;
  max-width: 320px;
}

.users__hint {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--warn-text);
}

.users__hint a {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.users {
  overflow: visible;
}

.users__none {
  padding: 20px 16px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.urow {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) 96px 104px 170px auto;
  align-items: center;
  gap: 14px;
  padding: 10px 10px 10px 16px;
}

.urow__av {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  border-radius: 50%;
  font-size: 12px;
  font-weight: 500;
  color: #fff;
  background: var(--color-smoke-gray);
}

.urow.is-invited .urow__av {
  color: var(--color-slate-gray);
  background: transparent;
  box-shadow: inset 0 0 0 1.5px var(--color-smoke-gray);
}

.urow.is-disabled {
  color: var(--color-slate-gray);
}

.urow.is-disabled .urow__who b {
  color: var(--color-slate-gray);
}

.urow__who {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.urow__who b {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  font-weight: 500;
}

.urow__who small {
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.urow__projects {
  display: flex;
  gap: 4px;
}

.urow__auth {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.urow__mfa {
  color: var(--status-ok);
}

.urow__nomfa {
  color: var(--status-warn);
}

.urow__nomfa.is-crit {
  color: var(--status-crit);
}

.urow__fixed {
  padding-left: 12px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

/* ——— Actions menu ——— */
.umenu {
  display: flex;
  flex-direction: column;
  padding: 4px;
}

.umenu button {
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

.umenu button:hover {
  background: var(--hover-bg);
}

.umenu button.is-danger {
  color: var(--status-crit);
}

@container (max-width: 820px) {
  .urow {
    grid-template-columns: auto minmax(0, 1fr) 150px auto;
  }

  .urow__projects,
  .urow__auth {
    display: none;
  }
}

@container (max-width: 520px) {
  .urow {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .urow__role {
    grid-column: 2;
    grid-row: 2;
    margin-left: -10px;
  }

  .urow__role .urow__fixed {
    padding-left: 10px;
  }
}
</style>
