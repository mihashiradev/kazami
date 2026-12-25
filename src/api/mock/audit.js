import { computed, ref, watch } from 'vue'
import { tr, useSettings } from '@/composables/useSettings'
import { AUDIT_GROUPS } from '@/lib/audit'
import { demoName } from '@/lib/people'
import { byAmount } from '@/data/amountMock'

// Audit log on demo data: what was done in this browser, and the history before that
const st = useSettings()
const PAGE = 30
const HOUR = 3_600_000
const [danil, anna, igor, maria, oleg] = ['danil', 'anna', 'igor', 'maria', 'oleg'].map(demoName)
const SEED = [
  [2, anna, 'updateRule', 'HostHighCpu', { threshold: [85, 90], forMs: [300000, 600000] }],
  [3, danil, 'storageTested', 'aws'],
  [5, igor, 'updateDashboard', 'Postgres'],
  [7, maria, 'createSilence', 'severity="warning"'],
  [9, igor, 'login'],
  [20, oleg, 'createIngestKey', 'staging-agents'],
  [22, danil, 'retentionChanged', '', { metricsDays: [30, 90], downsample: [false, true] }],
  [26, anna, 'setRole', 'oleg@kazami.local', null, { role: 'Editor' }],
  [31, anna, 'inviteUser', 'pavel@contractor.io'],
  [47, igor, 'createSource', 'redis-cache'],
  [50, maria, 'ackAlert', 'DiskAlmostFull'],
  [55, danil, 'securityChanged', '', { mfa: ['off', 'admins'], sessionHours: [24, 12] }],
  [71, oleg, 'loginFailed'],
  [72, oleg, 'login'],
  [80, danil, 'backupsChanged', '', { time: ['02:00', '03:00'], 'storage.bucket': ['kazami-test', 'kazami-backups'] }],
  [96, anna, 'createChannel', 'Telegram · on-call'],
  [101, igor, 'createProject', 'Staging'],
  [120, danil, 'mailChanged', '', { host: ['', 'smtp.kazami.local'], port: [25, 587] }],
  [140, anna, 'removeIngestKey', 'old-prometheus'],
  [168, danil, 'createToken', 'Grafana'],
]
const seeded = byAmount(SEED, { partial: SEED.slice(0, 6), min: SEED.slice(1, 2), empty: [] }).map(([h, by, action, target = '', diff, params], i) => ({
  id: `seed${i}`, at: Date.now() - h * HOUR, by, action: `settings.audit.${action}`, target, params, ip: `10.0.4.${20 + (i % 5)}`,
  changes: Object.entries(diff ?? {}).map(([field, [from, to]]) => ({ field, from, to })),
}))

const cell = (v) => `"${String(v).replace(/^[=+\-@]/, "'$&").replaceAll('"', '""')}"`

export function useAudit(filter) {
  const shown = ref(PAGE)
  watch(() => JSON.stringify(filter()), () => (shown.value = PAGE))
  const found = computed(() => {
    const { who, group, from, to } = filter()
    const keys = group && AUDIT_GROUPS[group].map((a) => `settings.audit.${a}`)
    return [...st.state.audit, ...seeded]
      .filter((a) => (!who || a.by === who) && (!keys || keys.includes(a.action)) && (!from || a.at >= from) && (!to || a.at < to))
      .map((a) => ({ ip: '127.0.0.1', changes: [], ...a, who: a.by, action: tr(a.action, a.params) }))
  })
  return {
    items: computed(() => found.value.slice(0, shown.value)),
    next: computed(() => (found.value.length > shown.value ? 'more' : '')),
    more: () => (shown.value += PAGE),
    ready: ref(true),
    busy: ref(false),
    failed: ref(''),
    canRead: computed(() => true),
    people: computed(() => st.state.users.filter((u) => u.status !== 'invited').map((u) => ({ value: u.name, label: u.name }))),
    file: computed(() => ({
      href: `data:text/csv;charset=utf-8,${encodeURIComponent(['time,actor,action,target', ...found.value.map((a) => [new Date(a.at).toISOString(), a.by, a.action, a.target].map(cell).join(','))].join('\n'))}`,
      name: 'audit-demo.csv',
    })),
  }
}
