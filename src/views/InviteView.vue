<script setup>
import { computed, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AuthPage from '@/components/account/AuthPage.vue'
import LinkFailed from '@/components/account/LinkFailed.vue'
import SetupField from '@/components/setup/SetupField.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { acceptInvite, getInvite } from '@/api/hub/links'
import { useAuth } from '@/composables/useAuth'
import { systemRole } from '@/lib/rbac'
import { ssoLabel } from '@/lib/ssoProviders'
import { t } from '@/i18n'

// Invitation by link: a new person sets a name and password, one who already has an account confirms
const auth = useAuth()
const route = useRoute()
const router = useRouter()
const token = route.params.token

const invite = ref(null)
const failed = ref(null)
getInvite(token).then(
  (v) => (invite.value = v),
  (e) => (failed.value = e),
)

const form = reactive({ name: '', password: '', repeat: '' })
const errors = ref({})
const error = ref('')
const busy = ref(false)
const me = computed(() => auth.user.value?.email)
const mine = computed(() => me.value === invite.value?.email)

function check() {
  const min = invite.value.passwordMin
  const e = {}
  if (!form.name.trim()) e.name = t('setup.owner.nameErr')
  if (form.password.length < min) e.password = t('setup.owner.passwordErr', { n: min })
  else if (form.password !== form.repeat) e.repeat = t('setup.owner.password2Err')
  return e
}

async function accept() {
  if (busy.value) return
  error.value = ''
  errors.value = invite.value.hasAccount ? {} : check()
  if (Object.keys(errors.value).length) return
  busy.value = true
  try {
    await acceptInvite(token, { name: form.name.trim(), password: form.password })
    await auth.reload()
    router.replace('/')
  } catch (e) {
    errors.value = e.fields ?? {}
    if (!errors.value.name && !errors.value.password) error.value = e.text ?? String(e)
  } finally {
    busy.value = false
  }
}
const roleName = computed(() => systemRole(invite.value.role)?.name ?? invite.value.role)
// Signing in with the provider accepts the invitation by itself: the email is confirmed there
const viaSso = () => location.assign(invite.value.sso.url)
const signIn = () => router.push({ path: me.value ? '/logout' : '/login', query: { next: route.fullPath } })
</script>

<template>
  <LinkFailed v-if="failed" :error="failed" :hint="t('hub.link.badInvite')" />

  <AuthPage
    v-else-if="invite"
    :title="t('hub.invite.title', { org: invite.orgName })"
    :text="t(invite.hasAccount ? 'hub.invite.textAccount' : invite.passwordAllowed ? 'hub.invite.textNew' : 'hub.invite.textSso', { role: roleName, email: invite.email })"
    :error="error"
  >
    <UiButton v-if="invite.sso && !invite.hasAccount" variant="primary" class="apage__go" @click="viaSso">{{ t('auth.login.ssoSignIn', { provider: ssoLabel(invite.sso.provider) }) }}</UiButton>
    <template v-if="!invite.hasAccount && invite.passwordAllowed">
      <p v-if="invite.sso" class="invite__or">{{ t('hub.invite.orPassword') }}</p>
      <input type="email" :value="invite.email" autocomplete="username" hidden readonly />
      <SetupField :label="t('setup.owner.name')" :error="errors.name">
        <input v-model="form.name" class="k-input" maxlength="80" autocomplete="name" :placeholder="t('setup.owner.namePh')" @keydown.enter="accept" />
      </SetupField>
      <SetupField :label="t('setup.owner.password')" :error="errors.password" :hint="t('setup.owner.passwordHint', { n: invite.passwordMin })">
        <SecretInput v-model="form.password" :mono="false" autocomplete="new-password" :invalid="!!errors.password" @enter="accept" />
      </SetupField>
      <SetupField :label="t('setup.owner.password2')" :error="errors.repeat">
        <SecretInput v-model="form.repeat" :mono="false" autocomplete="new-password" :invalid="!!errors.repeat" @enter="accept" />
      </SetupField>
    </template>
    <UiButton v-if="invite.hasAccount ? mine : invite.passwordAllowed" :variant="invite.sso && !invite.hasAccount ? 'ghost' : 'primary'" class="apage__go" :disabled="busy" @click="accept">{{ t('hub.invite.accept') }}</UiButton>
    <UiButton v-else-if="invite.hasAccount" variant="primary" class="apage__go" @click="signIn">{{ t('hub.invite.signIn', { email: invite.email }) }}</UiButton>
  </AuthPage>
</template>

<style scoped>
.invite__or {
  font-size: 13px;
  text-align: center;
  color: var(--color-slate-gray);
}
</style>
