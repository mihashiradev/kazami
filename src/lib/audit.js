// Audit log actions by topic — for the filter. Each hub action is in exactly one topic (checked by tools/i18n-check.mjs)
export const AUDIT_GROUPS = {
  access: [
    'login', 'loginFailed', 'logout', 'sessionRevoked', 'changePassword', 'resetPassword', 'enableMfa', 'disableMfa', 'newRecoveryCodes', 'resetMfa',
    'ssoLinked', 'ssoUserCreated', 'ssoFailed',
  ],
  people: [
    'inviteUser', 'resendInvite', 'revokeInvite', 'acceptInvite', 'setRole', 'disableUser', 'enableUser', 'removeUser', 'leaveOrg',
    'createRole', 'updateRole', 'removeRole', 'addToProject', 'setProjectRole', 'removeFromProject',
  ],
  keys: ['createToken', 'revokeToken', 'createIngestKey', 'revokeIngestKey', 'removeIngestKey'],
  projects: ['createProject', 'updateProject', 'removeProject'],
  sources: ['createSource', 'updateSource', 'removeSource', 'rejectSource', 'restoreSources', 'sourcesSettings', 'removeHost', 'moveHost', 'renameCluster', 'removeCluster', 'hostLogs', 'linkSource', 'createPattern', 'updatePattern', 'removePattern', 'createLogQuery', 'updateLogQuery', 'removeLogQuery', 'createLogMetric', 'removeLogMetric'],
  containers: ['startContainer', 'stopContainer', 'restartContainer', 'containerActionFailed', 'joinServices', 'splitServices', 'serviceType'],
  checks: ['createCheck', 'updateCheck', 'removeCheck', 'createStatusPage', 'updateStatusPage', 'removeStatusPage'],
  alerts: [
    'createRule', 'updateRule', 'removeRule', 'ackAlert', 'unackAlert', 'createSilence', 'updateSilence', 'removeSilence',
    'createChannel', 'updateChannel', 'removeChannel', 'giveChannel', 'createRoute', 'updateRoute', 'removeRoute', 'moveRoutes',
  ],
  dashboards: ['createDashboard', 'updateDashboard', 'removeDashboard'],
  settings: [
    'setupDone', 'createOrg', 'orgChanged', 'securityChanged', 'ipAllowlistChanged', 'ssoChanged', 'ssoSecret', 'ssoTested', 'retentionChanged',
    'mailChanged', 'mailPassword', 'mailTested', 'backupsChanged', 'backupNow', 'modulesChanged', 'tracesDeleted', 'logLevelChanged', 'storageSecret', 'storageTested', 'storageFailed',
    'addLlmKey', 'removeLlmKey', 'setModel', 'setFastModel', 'aiChanged',
  ],
}
