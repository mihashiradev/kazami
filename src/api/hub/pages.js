// Pages that already work with the hub. The router replaces the others with a placeholder.
export const pages = {
  projects: () => import('@/views/ProjectsView.vue'),
  project: () => import('@/views/ProjectView.vue'),
  projectSettings: () => import('@/views/project/ProjectSettings.vue'),
  settingsGeneral: () => import('@/views/settings/SettingsGeneral.vue'),
  settingsOrgs: () => import('@/views/settings/SettingsOrgs.vue'),
  settingsUsers: () => import('@/views/settings/SettingsUsers.vue'),
  settingsRoles: () => import('@/views/settings/SettingsRoles.vue'),
  settingsSso: () => import('@/views/settings/SettingsSso.vue'),
  ssoTest: () => import('@/views/SsoTestView.vue'),
  profile: () => import('@/views/ProfileView.vue'),
  help: () => import('@/views/HelpView.vue'),
  invite: () => import('@/views/InviteView.vue'),
  resetPassword: () => import('@/views/ResetPasswordView.vue'),
  mfa: () => import('@/views/MfaView.vue'),
  settingsApi: () => import('@/views/settings/SettingsApi.vue'),
  settingsSecurity: () => import('@/views/settings/SettingsSecurity.vue'),
}
