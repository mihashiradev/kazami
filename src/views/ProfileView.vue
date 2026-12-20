<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Camera, LogOut, Monitor, ShieldCheck, ShieldOff, Smartphone, Trash2 } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UserAvatar from '@/components/account/UserAvatar.vue'
import MfaSetup from '@/components/account/MfaSetup.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAuth } from '@/composables/useAuth'
import { useSettings } from '@/composables/useSettings'
import { roleLabel, useProjects } from '@/composables/useProjects'
import { tzLabel, tzOptions } from '@/lib/timezones'
import { localeTag, t } from '@/i18n'

// Profile: personal data and avatar, role and projects, preferences,
// personal notifications, password, second factor and sessions
const auth = useAuth()
const st = useSettings()
const pr = useProjects()
const router = useRouter()

const me = computed(() => auth.user.value)
const p = computed(() => auth.profile.value)
const ssoManaged = computed(() => st.state.sso.enabled && me.value.auth === 'sso')

// ——— Name: edit a draft, write only a non-empty value to the organization ———
const name = ref(me.value.name)
watch(name, (v) => v.trim() && (me.value.name = v.trim()))

// ——— Avatar: scale down to 160×160 and store as a data URL ———
const fileInput = ref(null)
const photoError = ref('')
function pickPhoto(e) {
  const file = e.target.files?.[0]
  e.target.value = ''
  if (!file) return
  if (!file.type.startsWith('image/')) return (photoError.value = t('profile.photo.notImage'))
  if (file.size > 10 * 1024 * 1024) return (photoError.value = t('profile.photo.tooBig'))
  photoError.value = ''
  const img = new Image()
  img.onload = () => {
    const S = 160
    const c = document.createElement('canvas')
    c.width = c.height = S
    const side = Math.min(img.width, img.height)
    c.getContext('2d').drawImage(img, (img.width - side) / 2, (img.height - side) / 2, side, side, 0, 0, S, S)
    p.value.avatar = c.toDataURL('image/jpeg', 0.86)
    URL.revokeObjectURL(img.src)
  }
  img.onerror = () => (photoError.value = t('profile.photo.broken'))
  img.src = URL.createObjectURL(file)
}

// "since December 2024": in ru/uk take the genitive case from the full date, in en the month and year
const since = computed(() => {
  const d = new Date(me.value.createdAt)
  const full = d.toLocaleDateString(localeTag(), { day: 'numeric', month: 'long', year: 'numeric' })
  return /^\d+\s/.test(full)
    ? full.replace(/^\d+\s/, '').replace(/\s?[гр]\.$/, '')
    : d.toLocaleDateString(localeTag(), { month: 'long', year: 'numeric' })
})
const myProjects = computed(() =>
  pr.projects.value
    .map((x) => ({ project: x, member: x.members.find((m) => m.email === me.value.email) }))
    .filter((x) => x.member),
)

// ——— Preferences ———
const orgTz = computed(() => st.state.org.timezone)
const tzChoices = computed(() => [{ value: 'org', label: t('profile.prefs.asOrgTz', { tz: tzLabel(orgTz.value) }) }, ...tzOptions()])
const timeChoices = computed(() => [
  { value: 'org', label: t('profile.prefs.asOrg') },
  { value: '24', label: '14:30' },
  { value: '12', label: '2:30 PM' },
])
const startChoices = [
  { value: '/', label: t('nav.overview') },
  { value: '/alerts', label: t('nav.alerts') },
  { value: '/hosts', label: t('nav.hosts') },
  { value: '/dashboards', label: t('nav.dashboards') },
  { value: '/ai', label: 'Kazami AI' },
]
const telegramOk = computed(() => /^@?[a-zA-Z0-9_]{5,32}$/.test(p.value.telegram))

// ——— Password ———
const pw = reactive({ open: false, current: '', next: '', repeat: '', error: '', done: false })
const minLen = computed(() => st.state.security.passwordMin)
const strength = computed(() => {
  const v = pw.next
  let s = 0
  if (v.length >= minLen.value) s++
  if (v.length >= minLen.value + 4) s++
  if (/[a-zа-яіїєґ]/.test(v) && /[A-ZА-ЯІЇЄҐ]/.test(v)) s++
  if (/\d/.test(v) && /[^\w\s]/.test(v)) s++
  return Math.min(s, 3)
})
const STRENGTH = [t('profile.password.weak'), t('profile.password.fair'), t('profile.password.good'), t('profile.password.strong')]
function savePassword() {
  if (!pw.current) return (pw.error = t('profile.password.errCurrent'))
  if (pw.next.length < minLen.value) return (pw.error = t('profile.password.errShort', minLen.value))
  if (pw.next === pw.current) return (pw.error = t('profile.password.errSame'))
  if (pw.next !== pw.repeat) return (pw.error = t('profile.password.errMismatch'))
  auth.changePassword()
  Object.assign(pw, { open: false, current: '', next: '', repeat: '', error: '', done: true })
}
const ago = (ms) => {
  const d = Math.round((Date.now() - ms) / 86400000)
  return d < 1 ? t('profile.today') : d < 31 ? t('format.dAgo', { n: d }) : t('profile.monthsAgo', { n: Math.round(d / 30) })
}

// ——— Second factor ———
const mfaSetup = ref(false)
const mfaRequired = computed(() => {
  const m = st.state.security.mfa
  return m === 'all' || (m === 'admins' && ['owner', 'admin'].includes(me.value.role))
})
const confirmMfaOff = ref(false)
function mfaOff() {
  if (!confirmMfaOff.value) return (confirmMfaOff.value = true)
  auth.setMfa(false)
  confirmMfaOff.value = false
}

// ——— Sessions ———
const since_ = (min) => (min < 60 ? t('format.minAgo', { n: min }) : min < 1440 ? t('format.hAgo', { n: Math.round(min / 60) }) : t('format.dAgo', { n: Math.round(min / 1440) }))
const current = computed(() => auth.session.value)
function logout() {
  auth.logout()
  router.replace('/login')
}
</script>

<template>
  <PageTopBar :title="t('nav.profile')" />

  <div v-if="me" class="profile">
    <header class="hero">
      <div class="hero__avatar">
        <UserAvatar :email="me.email" :name="me.name" :size="88" />
        <button type="button" class="hero__cam" :aria-label="t('profile.photo.upload')" :title="t('profile.photo.upload')" @click="fileInput.click()"><Camera :size="15" /></button>
        <input ref="fileInput" type="file" accept="image/*" hidden @change="pickPhoto" />
      </div>
      <div class="hero__text">
        <h1>{{ me.name }}</h1>
        <p>
          {{ me.email }}<template v-if="p.title"> · {{ p.title }}</template>
        </p>
        <p class="hero__meta">
          <UiBadge tone="muted"><ShieldCheck :size="11" />{{ auth.role.value?.name }}</UiBadge>
          {{ t(me.auth === 'sso' ? 'profile.hero.metaSso' : 'profile.hero.metaPassword', { org: st.state.org.name, since }) }}
        </p>
        <p v-if="photoError" class="spage__err">{{ photoError }}</p>
        <UiButton v-if="p.avatar" variant="quiet" size="sm" class="hero__rm" @click="p.avatar = null"><Trash2 />{{ t('profile.photo.remove') }}</UiButton>
      </div>
    </header>

    <div class="spage">
      <SettingsSection :title="t('profile.personal.title')">
        <div>
          <SettingRow :label="t('profile.personal.name')" :hint="t('profile.personal.nameHint')" wide>
            <input v-model="name" class="k-input spage__field" maxlength="60" />
          </SettingRow>
          <SettingRow :label="t('profile.personal.position')" wide>
            <input v-model.trim="p.title" class="k-input spage__field" maxlength="60" :placeholder="t('profile.personal.positionExample')" />
          </SettingRow>
          <SettingRow :label="t('profile.personal.email')" :hint="ssoManaged ? t('profile.personal.emailSso') : t('profile.personal.emailAdmin')" wide>
            <span class="spage__inline"><code>{{ me.email }}</code></span>
          </SettingRow>
          <SettingRow label="Telegram" :hint="t('profile.personal.telegramHint')" wide>
            <div class="spage__field">
              <input v-model.trim="p.telegram" class="k-input" placeholder="@username" maxlength="33" />
              <small v-if="p.telegram && !telegramOk" class="spage__err">{{ t('profile.personal.telegramErr') }}</small>
            </div>
          </SettingRow>
        </div>
      </SettingsSection>

      <SettingsSection :title="t('profile.roles.title')">
        <template #description>{{ auth.role.value?.description }}</template>
        <ul class="spage__list">
          <li class="acc">
            <span class="acc__name">{{ t('profile.roles.org', { name: st.state.org.name }) }}</span>
            <span class="acc__role">{{ auth.role.value?.name }}</span>
          </li>
          <li v-for="{ project, member } in myProjects" :key="project.id" class="acc">
            <RouterLink :to="`/projects/${project.id}`" class="acc__name">
              <UiLetterBadge :letter="project.letter" :tint="project.tint" size="sm" />{{ project.name }}
            </RouterLink>
            <span class="acc__role">{{ roleLabel(member.role) }}</span>
          </li>
        </ul>
        <p class="spage__muted">
          {{ t('profile.roles.changedByAdmin') }}
          <RouterLink v-if="auth.allowed('users')" to="/settings/roles" class="profile__link">{{ t('profile.roles.whatCan') }}</RouterLink>
        </p>
      </SettingsSection>

      <SettingsSection :title="t('profile.prefs.title')" :description="t('profile.prefs.description')">
        <div>
          <SettingRow :label="t('profile.prefs.timezone')">
            <UiSelect v-model="p.prefs.timezone" :options="tzChoices" />
          </SettingRow>
          <SettingRow :label="t('profile.prefs.timeFormat')">
            <UiSegmented v-model="p.prefs.timeFormat" :options="timeChoices" size="sm" :label="t('profile.prefs.timeFormat')" />
          </SettingRow>
          <SettingRow :label="t('profile.prefs.startPage')" :hint="t('profile.prefs.startPageHint')">
            <UiSelect v-model="p.prefs.startPage" :options="startChoices" />
          </SettingRow>
        </div>
      </SettingsSection>

      <SettingsSection :title="t('profile.notify.title')" :description="t('profile.notify.description')">
        <div>
          <SettingRow :label="t('profile.notify.email')" :hint="me.email">
            <UiSwitch v-model="p.notify.email" />
          </SettingRow>
          <SettingRow :label="t('profile.notify.telegram')" :hint="telegramOk ? p.telegram : t('profile.notify.telegramFirst')">
            <UiSwitch v-model="p.notify.telegram" :disabled="!telegramOk" />
          </SettingRow>
          <SettingRow :label="t('profile.notify.onlyMine')" :hint="t('profile.notify.onlyMineHint')">
            <UiSwitch v-model="p.notify.onlyMine" />
          </SettingRow>
          <SettingRow :label="t('profile.notify.quiet')" :hint="t('profile.notify.quietHint')">
            <UiSwitch v-model="p.notify.quiet" />
          </SettingRow>
          <SettingRow v-if="p.notify.quiet" :label="t('profile.notify.quietRange')">
            <span class="spage__inline">
              <input v-model="p.notify.quietFrom" class="k-input profile__time tnum" type="time" />—<input v-model="p.notify.quietTo" class="k-input profile__time tnum" type="time" />
            </span>
          </SettingRow>
        </div>
      </SettingsSection>

      <SettingsSection :title="t('profile.password.title')">
        <template v-if="ssoManaged && me.role !== 'owner'">
          <p class="spage__muted">{{ t('profile.password.ssoOnly') }}</p>
        </template>
        <template v-else>
          <p class="spage__muted">
            {{ t('profile.password.changed', { ago: ago(p.passwordChangedAt) }) }}
            <template v-if="ssoManaged">{{ t('profile.password.ownerFallback') }}</template>
          </p>
          <p v-if="pw.done" class="profile__ok">{{ t('profile.password.done') }}</p>
          <UiButton v-if="!pw.open" variant="ghost" size="sm" class="profile__btn" @click="(pw.open = true), (pw.done = false)">{{ t('profile.password.change') }}</UiButton>
          <div v-else class="pwform">
            <label class="k-field"><span>{{ t('profile.password.current') }}</span><SecretInput v-model="pw.current" autocomplete="current-password" :mono="false" @enter="savePassword" /></label>
            <label class="k-field">
              <span>{{ t('profile.password.new', minLen) }}</span>
              <SecretInput v-model="pw.next" autocomplete="new-password" :mono="false" @enter="savePassword" />
              <span v-if="pw.next" class="pwmeter" :class="`is-${strength}`"><i /><i /><i /><i /><small>{{ STRENGTH[strength] }}</small></span>
            </label>
            <label class="k-field"><span>{{ t('profile.password.repeat') }}</span><SecretInput v-model="pw.repeat" autocomplete="new-password" :mono="false" @enter="savePassword" /></label>
            <p v-if="pw.error" class="spage__err">{{ pw.error }}</p>
            <div class="spage__inline">
              <UiButton variant="primary" size="sm" @click="savePassword">{{ t('profile.password.save') }}</UiButton>
              <UiButton variant="quiet" size="sm" @click="Object.assign(pw, { open: false, current: '', next: '', repeat: '', error: '' })">{{ t('common.cancel') }}</UiButton>
            </div>
          </div>
        </template>
      </SettingsSection>

      <SettingsSection :title="t('profile.mfa.title')">
        <template #description>{{ t('profile.mfa.description') }}</template>
        <template v-if="me.mfa">
          <p class="mfa-state is-on"><ShieldCheck :size="16" />{{ t('profile.mfa.on', p.recoveryLeft) }}</p>
          <div class="spage__inline">
            <UiButton v-if="!mfaSetup" variant="ghost" size="sm" @click="mfaSetup = true">{{ t('profile.mfa.reconnect') }}</UiButton>
            <UiButton v-if="!mfaRequired" :variant="confirmMfaOff ? 'primary' : 'quiet'" size="sm" @click="mfaOff">
              {{ confirmMfaOff ? t('profile.mfa.confirmOff') : t('profile.mfa.turnOff') }}
            </UiButton>
            <small v-else class="spage__muted">{{ t('profile.mfa.cantOff') }}</small>
          </div>
        </template>
        <template v-else-if="!mfaSetup">
          <p class="mfa-state"><ShieldOff :size="16" />{{ mfaRequired ? t('profile.mfa.offRequired') : t('profile.mfa.off') }}</p>
          <UiButton variant="primary" size="sm" class="profile__btn" @click="mfaSetup = true">{{ t('profile.mfa.setup') }}</UiButton>
        </template>
        <MfaSetup v-if="mfaSetup" :email="me.email" @cancel="mfaSetup = false" @done="(auth.setMfa(true), (mfaSetup = false))" />
      </SettingsSection>

      <SettingsSection :title="t('profile.sessions.title')" class="is-full">
        <template #actions>
          <UiButton v-if="p.sessions.length" variant="ghost" size="sm" @click="auth.revokeOtherSessions()">{{ t('profile.sessions.revokeOthers') }}</UiButton>
          <UiButton variant="ghost" size="sm" @click="logout"><LogOut />{{ t('account.menu.signOut') }}</UiButton>
        </template>
        <ul class="spage__list">
          <li class="sess">
            <Monitor :size="18" class="sess__icon" />
            <span class="sess__text">
              <b>{{ current?.device }} <UiBadge tone="ok">{{ t('profile.sessions.thisBrowser') }}</UiBadge></b>
              <small>{{ t(current?.method === 'sso' ? 'profile.sessions.viaSso' : 'profile.sessions.viaPassword', { ago: ago(current?.at) }) }}</small>
            </span>
          </li>
          <TransitionGroup name="sess">
            <li v-for="s in p.sessions" :key="s.id" class="sess">
              <component :is="/iPhone|Android/.test(s.device) ? Smartphone : Monitor" :size="18" class="sess__icon" />
              <span class="sess__text">
                <b>{{ s.device }}</b>
                <small class="tnum">{{ s.placeKey ? t(`auth.place.${s.placeKey}`) : s.place }} · {{ s.ip }} · {{ since_(s.lastMin) }}</small>
              </span>
              <UiButton variant="quiet" size="sm" @click="auth.revokeSession(s.id)">{{ t('profile.sessions.revoke') }}</UiButton>
            </li>
          </TransitionGroup>
        </ul>
      </SettingsSection>
    </div>
  </div>
</template>

<style scoped src="./settings/page.css"></style>
<style scoped>
.profile {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
}

.hero {
  display: flex;
  align-items: center;
  gap: 22px;
  margin-bottom: 24px;
}

.hero__avatar {
  position: relative;
  flex: none;
}

.hero__cam {
  position: absolute;
  right: -2px;
  bottom: -2px;
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 50%;
  color: var(--color-ink-black);
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle-2);
  transition: transform 0.15s var(--ease-out);
}

.hero__cam:hover {
  transform: scale(1.08);
}

.hero__text {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  min-width: 0;
}

.hero h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: 36px;
  font-weight: 400;
  letter-spacing: -0.5px;
}

.hero p {
  font-size: 14px;
  color: var(--color-slate-gray);
  overflow-wrap: anywhere;
}

.hero__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 13px !important;
}

.hero__meta :deep(.ui-badge) {
  gap: 4px;
}

.hero__rm {
  margin-left: -8px;
}

.profile__link {
  color: var(--color-ink-black);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.profile__time {
  width: 104px;
}

.profile__ok {
  font-size: 13px;
  color: var(--status-ok);
}

.profile__btn {
  align-self: flex-start;
}

/* ——— Access ——— */
.acc {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 44px;
  padding: 6px 16px;
  font-size: 13.5px;
}

.acc__name {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

a.acc__name:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.acc__role {
  font-size: 13px;
  color: var(--color-slate-gray);
}

/* ——— Password ——— */
.pwform {
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-width: 420px;
}

.pwmeter {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 2px;
}

.pwmeter i {
  width: 36px;
  height: 4px;
  border-radius: 9999px;
  background: rgb(0 0 0 / 0.08);
  transition: background 0.2s;
}

.pwmeter small {
  margin-left: 6px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.pwmeter.is-0 i:nth-child(-n + 1) {
  background: var(--status-crit);
}

.pwmeter.is-1 i:nth-child(-n + 2) {
  background: var(--status-warn);
}

.pwmeter.is-2 i:nth-child(-n + 3) {
  background: #7fae5a;
}

.pwmeter.is-3 i {
  background: var(--status-ok);
}

/* ——— 2FA ——— */
.mfa-state {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  color: #a8691a;
}

.mfa-state.is-on {
  color: #2c6a3e;
}

/* ——— Sessions ——— */
.sess {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 14px;
  min-height: 56px;
  padding: 8px 10px 8px 16px;
}

.sess__icon {
  color: var(--color-slate-gray);
}

.sess__text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.sess__text b {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  font-weight: 500;
}

.sess__text small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.sess-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.sess-leave-to {
  opacity: 0;
  transform: translateX(12px);
}

@media (max-width: 1023.98px) {
  .profile {
    padding: 24px 28px 72px;
  }
}

@media (max-width: 639.98px) {
  .profile {
    padding: 18px 14px 64px;
  }

  .hero {
    gap: 16px;
  }

  .hero h1 {
    font-size: 28px;
  }
}
</style>
