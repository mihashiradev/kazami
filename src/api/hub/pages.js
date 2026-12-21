// Pages that already work with the hub. The router replaces the others with a placeholder.
export const pages = {
  profile: () => import('@/views/ProfileView.vue'),
  help: () => import('@/views/HelpView.vue'),
  invite: () => import('@/views/InviteView.vue'),
  resetPassword: () => import('@/views/ResetPasswordView.vue'),
  mfa: () => import('@/views/MfaView.vue'),
  settingsApi: () => import('@/views/settings/SettingsApi.vue'),
  settingsSecurity: () => import('@/views/settings/SettingsSecurity.vue'),
}
