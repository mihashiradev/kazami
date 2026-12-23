// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'No access',
    read: 'View',
    write: 'Edit',
  },
  resources: {
    hosts: { label: 'Hosts and agents', hint: 'Adding hosts, tags, removing agents' },
    containers: { label: 'Control of containers', hint: 'Start, stop and restart where the server allows it' },
    telemetry: { label: 'Metrics and logs', hint: 'Metrics explorer, log search, container logs' },
    dashboards: { label: 'Dashboards', hint: 'Creating and editing dashboards' },
    alerts: { label: 'Alert rules', hint: 'Thresholds, conditions, severity' },
    incidents: { label: 'Alert response', hint: 'Acknowledge, silence' },
    notifications: { label: 'Notifications', hint: 'Channels and routes' },
    sources: { label: 'Sources and ingest keys', hint: 'Connecting sources, issuing keys' },
    ai: { label: 'Kazami AI', hint: 'AI chats over monitoring data' },
    projects: { label: 'Projects', hint: 'Creating projects and their settings' },
    users: { label: 'Users and roles', hint: 'Invitations and roles' },
    org: { label: 'Organization settings', hint: 'Hub, SSO, retention, backups, LLM keys, API tokens' },
  },
  roles: {
    owner: { name: 'Owner', description: 'Full access, including deleting the organization and transferring ownership' },
    admin: { name: 'Admin', description: 'Manages everything except organization ownership' },
    editor: { name: 'Engineer', description: 'Works with monitoring: hosts, dashboards, rules, alert response' },
    viewer: { name: 'Viewer', description: 'View only: charts, logs, alerts' },
  },
}
