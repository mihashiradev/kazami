<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { BookOpen, ChevronsUpDown, Keyboard, LogOut, ShieldCheck, UserRound } from 'lucide-vue-next'
import UiPopover from '@/components/ui/UiPopover.vue'
import UserAvatar from './UserAvatar.vue'
import { useAuth } from '@/composables/useAuth'
import { useLayout } from '@/composables/useLayout'
import { useOrganizations } from '@/composables/useOrganizations'
import { t } from '@/i18n'

// Account at the bottom of the menu: who is signed in, with what role; profile, documentation and sign-out
const auth = useAuth()
const router = useRouter()
const { openPalette } = useLayout()
const { current: org } = useOrganizations()
const open = ref(false)

function go(to, close) {
  close()
  router.push(to)
}
function logout(close) {
  close()
  auth.logout()
  router.replace('/login')
}
</script>

<template>
  <UiPopover v-if="auth.user.value" v-model:open="open" :width="300" side="top" class="account">
    <template #trigger="{ toggle }">
      <button type="button" class="account__trigger" :class="{ 'is-open': open }" :aria-expanded="open" :aria-label="t('account.menu.label')" @click="toggle">
        <UserAvatar :email="auth.user.value.email" :name="auth.user.value.name" :size="30" />
        <span class="account__text">
          <b>{{ auth.user.value.name }}</b>
          <small>{{ auth.role.value?.name }}</small>
        </span>
        <ChevronsUpDown :size="14" class="account__chev" />
      </button>
    </template>

    <template #default="{ close }">
      <div class="amenu">
        <div class="amenu__who">
          <UserAvatar :email="auth.user.value.email" :name="auth.user.value.name" :size="40" />
          <span class="amenu__text">
            <b>{{ auth.user.value.name }}</b>
            <small>{{ auth.user.value.email }}</small>
            <small class="amenu__role" :title="`${auth.role.value?.name} · ${org?.name}`"><ShieldCheck :size="12" /><span>{{ auth.role.value?.name }} · {{ org?.name }}</span></small>
          </span>
        </div>
        <div class="amenu__sep" />
        <button type="button" @click="go('/profile', close)"><UserRound :size="16" />{{ t('nav.profile') }}</button>
        <button type="button" @click="(close(), openPalette())"><Keyboard :size="16" />{{ t('account.menu.search') }}<kbd>Ctrl K</kbd></button>
        <button type="button" @click="go('/help', close)"><BookOpen :size="16" />{{ t('nav.help') }}</button>
        <div class="amenu__sep" />
        <button type="button" class="is-danger" @click="logout(close)"><LogOut :size="16" />{{ t('account.menu.signOut') }}</button>
      </div>
    </template>
  </UiPopover>
</template>

<style scoped>
.account {
  flex: 1;
  min-width: 0;
}

.account__trigger {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-width: 0;
  padding: 6px 8px 6px 6px;
  border-radius: 12px;
  text-align: left;
  transition: background 0.15s;
}

.account__trigger:hover,
.account__trigger.is-open {
  background: var(--hover-bg);
}

.account__text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  line-height: 1.25;
}

.account__text b,
.account__text small {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.account__text b {
  font-size: 13.5px;
  font-weight: 500;
}

.account__text small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.account__chev {
  flex: none;
  color: var(--color-slate-gray);
}

/* ——— Menu ——— */
.amenu {
  display: flex;
  flex-direction: column;
}

.amenu__who {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 8px 10px;
}

.amenu__text {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.amenu__who b {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  font-size: 14px;
  font-weight: 500;
}

.amenu__who small {
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.amenu__role {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 2px;
}

.amenu__role svg {
  flex: none;
}

.amenu__role span {
  overflow: hidden;
  text-overflow: ellipsis;
}

.amenu__sep {
  height: 1px;
  margin: 4px 0;
  background: var(--border-hairline);
}

.amenu button {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 34px;
  padding: 0 10px;
  border-radius: 9px;
  font-size: 13.5px;
  text-align: left;
  transition: background 0.12s;
}

.amenu button svg {
  color: var(--color-slate-gray);
}

.amenu button:hover {
  background: var(--hover-bg);
}

.amenu kbd {
  margin-left: auto;
  font-family: inherit;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.amenu button.is-danger,
.amenu button.is-danger svg {
  color: var(--status-crit);
}
</style>
