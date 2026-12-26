// Logs from files on demo hosts: what is collected, what the agent found and where it is allowed
const NGINX = { path: '/var/log/nginx/*.log', name: 'nginx', kind: 'nginx' }

/** Files already being collected; kind — what lines are written to them */
export const LOG_FILES = {
  'web-01': [NGINX],
  'web-02': [NGINX],
  'db-01': [{ path: '/var/log/pgbackrest/shop-backup.log', name: 'pgbackrest', kind: 'backup' }],
  'worker-01': [{ path: '/srv/reports/logs/*.log', name: 'reports', kind: 'generic', code: 'forbidden' }],
}

const COMMON = ['/var/log/dpkg.log', '/var/log/unattended-upgrades/unattended-upgrades.log', '/var/log/fail2ban.log']
const FOUND = {
  'web-01': ['/var/log/nginx/access.log', '/var/log/nginx/error.log'],
  'web-02': ['/var/log/nginx/access.log', '/var/log/nginx/error.log'],
  'db-01': ['/var/log/pgbackrest/shop-backup.log', '/var/log/pgbackrest/shop-archive.log'],
  'cache-01': ['/var/log/redis/redis-server.log', '/var/log/redis/sentinel.log'],
}
const ALPINE = ['/var/log/apk.log']
const OLD = ['rpi-gw'] // the agent is old and does not read files
const OFF = ['edge-sg-1'] // the server owner has forbidden it

export function accessMock({ id, os }) {
  const state = OLD.includes(id) ? '' : OFF.includes(id) ? 'off' : 'on'
  const on = state === 'on'
  return { state, folders: on ? ['/var/log'] : [], found: on ? [...(FOUND[id] ?? []), ...(/Alpine/.test(os) ? ALPINE : COMMON)] : [] }
}
