<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { Camera, CircleAlert, LogOut, Monitor, ShieldCheck, ShieldOff, Smartphone, Trash2 } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import OverviewMode from '@/components/settings/OverviewMode.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import PushDevices from '@/components/account/PushDevices.vue'
import TelegramLinks from '@/components/account/TelegramLinks.vue'
import UserAvatar from '@/components/account/UserAvatar.vue'
import MfaSetup from '@/components/account/MfaSetup.vue'
import RecoveryCodes from '@/components/account/RecoveryCodes.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAuth } from '@/composables/useAuth'
import { pages } from '@backend/pages'
import { tzLabel, tzOptions } from '@/lib/timezones'
import { vColumns } from '@/lib/columns'
import { LOCALES, locale, localeTag, t } from '@/i18n'

// Profile: personal data and avatar, role and projects, preferences,
// personal notifications, password, second factor and sessions
const auth = useAuth()

const me = computed(() => auth.user.value)
const p = computed(() => auth.profile.value)
const org = computed(() => auth.org.value)
const ssoManaged = computed(() => auth.policy.value.ssoManaged)

/** Run an action; show a refusal in its section */
const failure = reactive({ mfa: '', sessions: '' })
async function run(place, action) {
  failure[place] = ''
  try {
    return await action()
  } catch (e) {
    failure[place] = e.text ?? String(e)
  }
}

// ——— Name: edit a draft, write only a non-empty value to the organization ———
const name = ref(me.value.name)
watch(name, (v) => v.trim() && auth.rename(v.trim()))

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

// ——— Preferences ———
const tzChoices = computed(() => [
  { value: 'org', label: org.value ? t('profile.prefs.asOrgTz', { tz: tzLabel(org.value.timezone) }) : t('profile.prefs.asOrg') },
  ...tzOptions(p.value.prefs.timezone),
])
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
const minLen = computed(() => auth.policy.value.passwordMin)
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
async function savePassword() {
  if (!pw.current) return (pw.error = t('profile.password.errCurrent'))
  if (pw.next.length < minLen.value) return (pw.error = t('profile.password.errShort', minLen.value))
  if (pw.next === pw.current) return (pw.error = t('profile.password.errSame'))
  if (pw.next !== pw.repeat) return (pw.error = t('profile.password.errMismatch'))
  try {
    await auth.changePassword(pw.current, pw.next)
  } catch (e) {
    return (pw.error = e.text ?? String(e))
  }
  Object.assign(pw, { open: false, current: '', next: '', repeat: '', error: '', done: true })
}
const ago = (ms) => {
  const d = Math.round((Date.now() - ms) / 86400000)
  return d < 1 ? t('profile.today') : d < 31 ? t('format.dAgo', { n: d }) : t('profile.monthsAgo', { n: Math.round(d / 30) })
}

// ——— Second factor ———
const mfaSetup = ref(false)
const mfaRequired = computed(() => auth.policy.value.mfaRequired)
// Turning off and new codes need the password: the session could have been left open
const confirm = reactive({ what: null, password: '' }) // what: off | codes
const newCodes = ref(null)
function ask(what) {
  Object.assign(confirm, { what, password: '' })
  failure.mfa = ''
}
async function confirmed() {
  if (!confirm.password) return (failure.mfa = t('profile.password.errCurrent'))
  const ok = await run('mfa', async () => {
    if (confirm.what === 'off') await auth.disableMfa(confirm.password)
    else newCodes.value = await auth.newRecoveryCodes(confirm.password)
    return true
  })
  if (ok) ask(null)
}
async function mfaDone() {
  await run('mfa', auth.reload)
  mfaSetup.value = false
}

// ——— Sessions ———
const sessions = auth.sessions
run('sessions', auth.loadSessions)
function lastSeen(s) {
  const min = Math.max(1, Math.round((Date.now() - s.lastAt) / 60000))
  return min < 60 ? t('format.minAgo', { n: min }) : min < 1440 ? t('format.hAgo', { n: Math.round(min / 60) }) : t('format.dAgo', { n: Math.round(min / 1440) })
}
const sessionNote = (s) =>
  [s.current ? t(s.method === 'sso' ? 'profile.sessions.viaSso' : 'profile.sessions.viaPassword', { ago: ago(s.at) }) : s.place, s.ip, s.current ? '' : lastSeen(s)]
    .filter(Boolean)
    .join(' · ')
</script>

<template>
  <PageTopBar :title="t('nav.profile')" />

  <div v-if="me" class="profile">
    <p v-if="auth.saveError.value" class="profile__unsaved" role="alert"><CircleAlert :size="15" />{{ t('profile.notSaved', { error: auth.saveError.value }) }}</p>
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
          <template v-if="org">
            <UiBadge tone="muted"><ShieldCheck :size="11" />{{ auth.role.value?.name }}</UiBadge>
            {{ t(me.auth === 'sso' ? 'profile.hero.metaSso' : 'profile.hero.metaPassword', { org: org.name, since }) }}
          </template>
          <template v-else>{{ t('profile.hero.noOrg') }}</template>
        </p>
        <p v-if="photoError" class="spage__err">{{ photoError }}</p>
        <UiButton v-if="p.avatar" variant="quiet" size="sm" class="hero__rm" @click="p.avatar = ''"><Trash2 />{{ t('profile.photo.remove') }}</UiButton>
      </div>
    </header>

    <div v-columns="1240" class="spage">
      <SettingsSection :title="t('profile.personal.title')">
        <div>
          <SettingRow :label="t('profile.personal.name')" :hint="t('profile.personal.nameHint')" wide>
            <input v-model="name" class="k-input spage__field" maxlength="80" />
          </SettingRow>
          <SettingRow :label="t('profile.personal.position')" wide>
            <input v-model.trim="p.title" class="k-input spage__field" maxlength="80" :placeholder="t('profile.personal.positionExample')" />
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

      <SettingsSection v-if="org" :title="t('profile.roles.title')">
        <template #description>{{ auth.role.value?.description }}</template>
        <ul class="spage__list">
          <li class="acc">
            <span class="acc__name">{{ t('profile.roles.org', { name: org.name }) }}</span>
            <span class="acc__role">{{ auth.role.value?.name }}</span>
          </li>
          <li v-for="project in auth.projects.value" :key="project.id" class="acc">
            <RouterLink :to="`/projects/${project.id}`" class="acc__name">
              <UiLetterBadge :letter="project.letter" :tint="project.tint" size="sm" />{{ project.name }}
            </RouterLink>
            <span class="acc__role">{{ project.role }}</span>
          </li>
        </ul>
        <p class="spage__muted">
          {{ t('profile.roles.changedByAdmin') }}
          <RouterLink v-if="pages.settingsRoles && auth.allowed('users')" to="/settings/roles" class="profile__link">{{ t('profile.roles.whatCan') }}</RouterLink>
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
          <SettingRow :label="t('profile.prefs.language')">
            <UiSegmented :model-value="locale" :options="LOCALES" size="sm" :label="t('profile.prefs.language')" @update:model-value="auth.setLanguage" />
          </SettingRow>
          <SettingRow :label="t('profile.prefs.startPage')" :hint="t('profile.prefs.startPageHint')">
            <UiSelect v-model="p.prefs.startPage" :options="startChoices" />
          </SettingRow>
        </div>
      </SettingsSection>

      <!-- Whoever has "Settings" chooses the view there -->
      <OverviewMode v-if="!auth.allowed('org')" />

      <SettingsSection :title="t('profile.notify.title')" :description="t('profile.notify.description')">
        <div>
          <SettingRow :label="t('profile.notify.email')" :hint="me.email">
            <UiSwitch v-model="p.notify.email" />
          </SettingRow>
          <TelegramLinks v-model="p.notify.telegram" />
          <PushDevices />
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
            <template v-if="p.passwordChangedAt">{{ t('profile.password.changed', { ago: ago(p.passwordChangedAt) }) }}</template>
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
        <MfaSetup v-if="mfaSetup" @cancel="mfaSetup = false" @done="mfaDone" />
        <div v-else-if="newCodes" class="profile__codes">
          <p>{{ t('profile.mfa.newCodesText') }}</p>
          <RecoveryCodes :codes="newCodes" @done="newCodes = null" />
        </div>
        <template v-else-if="me.mfa">
          <p class="mfa-state is-on"><ShieldCheck :size="16" />{{ t('profile.mfa.on', p.recoveryLeft) }}</p>
          <div v-if="confirm.what" class="pwform">
            <label class="k-field">
              <span>{{ t(confirm.what === 'off' ? 'profile.mfa.passwordOff' : 'profile.mfa.passwordCodes') }}</span>
              <SecretInput v-model="confirm.password" autocomplete="current-password" :mono="false" @enter="confirmed" />
            </label>
            <div class="spage__inline">
              <UiButton variant="primary" size="sm" @click="confirmed">{{ t(confirm.what === 'off' ? 'profile.mfa.turnOff' : 'profile.mfa.newCodes') }}</UiButton>
              <UiButton variant="quiet" size="sm" @click="ask(null)">{{ t('common.cancel') }}</UiButton>
            </div>
          </div>
          <div v-else class="spage__inline">
            <UiButton variant="ghost" size="sm" @click="ask('codes')">{{ t('profile.mfa.newCodes') }}</UiButton>
            <UiButton v-if="!mfaRequired" variant="quiet" size="sm" @click="ask('off')">{{ t('profile.mfa.turnOff') }}</UiButton>
            <small v-else class="spage__muted">{{ t('profile.mfa.cantOff') }}</small>
          </div>
        </template>
        <template v-else>
          <p class="mfa-state"><ShieldOff :size="16" />{{ mfaRequired ? t('profile.mfa.offRequired') : t('profile.mfa.off') }}</p>
          <UiButton variant="primary" size="sm" class="profile__btn" @click="mfaSetup = true">{{ t('profile.mfa.setup') }}</UiButton>
        </template>
        <p v-if="failure.mfa" class="spage__err" role="alert">{{ failure.mfa }}</p>
      </SettingsSection>

      <SettingsSection :title="t('profile.sessions.title')" class="is-full">
        <template #actions>
          <UiButton v-if="sessions.length > 1" variant="ghost" size="sm" @click="run('sessions', auth.revokeOtherSessions)">{{ t('profile.sessions.revokeOthers') }}</UiButton>
          <UiButton variant="ghost" size="sm" @click="$router.push('/logout')"><LogOut />{{ t('account.menu.signOut') }}</UiButton>
        </template>
        <p v-if="failure.sessions" class="spage__err" role="alert">{{ failure.sessions }}</p>
        <TransitionGroup name="sess" tag="ul" class="spage__list">
          <li v-for="s in sessions" :key="s.id" class="sess">
            <component :is="/iPhone|Android/.test(s.device) ? Smartphone : Monitor" :size="18" class="sess__icon" />
            <span class="sess__text">
              <b>{{ s.device }} <UiBadge v-if="s.current" tone="ok">{{ t('profile.sessions.thisBrowser') }}</UiBadge></b>
              <small class="tnum">{{ sessionNote(s) }}</small>
            </span>
            <UiButton v-if="!s.current" variant="quiet" size="sm" @click="run('sessions', () => auth.revokeSession(s.id))">{{ t('profile.sessions.revoke') }}</UiButton>
          </li>
        </TransitionGroup>
      </SettingsSection>
    </div>
  </div>
</template>

<style scoped src="./settings/page.css">
.profile__unsaved {
  display: flex;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 16px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--crit-deep);
  background: color-mix(in srgb, var(--status-crit) 10%, transparent);
}

.profile__unsaved svg {
  flex: none;
  margin-top: 1px;
}

.profile__codes {
  display: flex;
  flex-direction: column;
  gap: 12px;
  font-size: 13px;
  line-height: 1.5;
}
</style>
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
  background: rgb(var(--tone) / 0.08);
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
  color: var(--warn-mid);
}

.mfa-state.is-on {
  color: var(--green-accent);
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
