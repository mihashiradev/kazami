// Sign-in providers: captions and hints for the connection fields
import { t } from '@/i18n'

export const SSO_PROVIDERS = [
  { value: 'keycloak', label: 'Keycloak', issuer: 'https://sso.company.com/realms/main', groups: 'groups' },
  { value: 'okta', label: 'Okta', issuer: 'https://company.okta.com', groups: 'groups' },
  { value: 'entra', label: 'Microsoft Entra ID', issuer: 'https://login.microsoftonline.com/<tenant>/v2.0', groups: 'groups' },
  { value: 'google', label: 'Google Workspace', issuer: 'https://accounts.google.com', groups: '' },
  { value: 'authentik', label: 'authentik', issuer: 'https://auth.company.com/application/o/kazami/', groups: 'groups' },
  { value: 'other', label: t('settings.sso.otherOidc'), issuer: 'https://…', groups: 'groups' },
]

const SHORT = { keycloak: 'Keycloak', okta: 'Okta', entra: 'Microsoft', google: 'Google', authentik: 'authentik' }
/** Name on the sign-in button */
export const ssoLabel = (provider) => SHORT[provider] ?? t('auth.sso.generic')
