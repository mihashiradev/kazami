// Clusters: state in words, reasons and row order. The same for the demo and the hub
import { t } from '@/i18n'

/** Which clusters Kazami supports */
export const CLUSTER_KIND = { swarm: 'Docker Swarm' }

export const CLUSTER_STATE = {
  ok: { label: t('clusters.state.ok'), tone: 'ok', dot: 'ok' },
  partial: { label: t('clusters.state.partial'), tone: 'warn', dot: 'warn' },
  down: { label: t('clusters.state.down'), tone: 'crit', dot: 'crit' },
  silent: { label: t('clusters.state.silent'), tone: 'muted', dot: 'off' },
}
const RANK = { down: 0, partial: 1, silent: 2, ok: 3 }
export const sortClusters = (rows) => [...rows].sort((a, b) => RANK[a.state] - RANK[b.state] || a.name.localeCompare(b.name, 'en', { numeric: true }))

export const isShort = (s) => s.running < s.desired
const badNode = (n) => n.state !== 'ready'

/** State in one phrase: "Running, but 2 services are short of containers" */
export function phraseOf(c) {
  if (c.state === 'silent') return t('clusters.phrase.silent')
  if (c.problem === 'no_leader') return t('clusters.phrase.noLeader')
  const nodes = c.nodes.filter(badNode).length
  const short = c.services.filter(isShort).length
  const what = [nodes && t('clusters.phrase.nodes', nodes), short && t('clusters.phrase.services', short)].filter(Boolean)
  if (!what.length) return t('clusters.phrase.ok', { nodes: t('clusters.nodes', c.nodes.length), services: t('clusters.services', c.services.length) })
  return t('clusters.phrase.but', { what: what.join(t('clusters.phrase.and')) })
}

const REASONS = ['no_place', 'image', 'exit', 'start', 'health', 'node', 'starting']
/** Why a slot is empty. An unknown code is from a newer hub */
export const reasonText = (code) => t(`clusters.reason.${REASONS.includes(code) ? code : 'other'}`)
export const troubleTone = (x) => (x.reason === 'starting' ? 'warn' : 'crit')

/** Cluster server: ready, not responding, in maintenance */
export function nodeState(n) {
  if (badNode(n)) return { label: t('clusters.node.down'), dot: 'crit', tone: 'crit' }
  if (n.availability === 'drain') return { label: t('clusters.node.drain'), dot: 'off', tone: 'muted' }
  if (n.availability === 'pause') return { label: t('clusters.node.pause'), dot: 'off', tone: 'muted' }
  return { label: t('clusters.node.ready'), dot: 'ok', tone: 'ok' }
}
export const roleText = (n) => t(`clusters.role.${n.leader ? 'leader' : n.role}`)
const NODE_RANK = (n) => (badNode(n) ? 0 : n.availability !== 'active' ? 1 : 2)
export const sortNodes = (rows) => [...rows].sort((a, b) => NODE_RANK(a) - NODE_RANK(b) || (a.role === 'worker') - (b.role === 'worker') || a.name.localeCompare(b.name, 'en', { numeric: true }))
export const sortClusterServices = (rows) => [...rows].sort((a, b) => isShort(b) - isShort(a) || a.stack.localeCompare(b.stack) || a.name.localeCompare(b.name, 'en', { numeric: true }))

const FEW = 5 // this many lines on a lane are still readable
const mean = (list) => (list.length ? list.reduce((a, b) => a + b, 0) / list.length : null)
/** Many servers — the busiest and the average, otherwise a line for each */
function ofNodes(rows) {
  if (rows.length <= FEW) return rows
  const at = (i) => rows.map((r) => r.values[i]).filter((v) => v != null)
  const over = (fn) => rows[0].values.map((_, i) => (at(i).length ? fn(at(i)) : null))
  return [{ name: t('clusters.page.busiest'), values: over((v) => Math.max(...v)) }, { name: t('clusters.page.average'), values: over(mean) }]
}

/** Page lanes: how many containers are needed and running, and the load of the servers */
export function clusterLanes({ running, desired, cpu, mem }) {
  const last = (v) => v?.findLast((x) => x != null) ?? null
  const work = running && {
    id: 'running', title: t('clusters.page.containers'), unit: '', decimals: 0, head: 'first',
    sub: last(desired) == null ? '' : t('clusters.page.ofNeeded', { n: last(desired) }), level: last(running) < last(desired) ? 'warn' : 'ok',
    series: [{ name: t('clusters.page.running'), values: running }, { name: t('clusters.page.needed'), values: desired }], colors: ['var(--series-1)', 'var(--series-2)'],
  }
  const load = (id, title, rows) => rows.length && { id, title, unit: '%', decimals: 0, max: 100, head: 'max', series: ofNodes(rows) }
  return [
    { key: 'work', title: t('clusters.page.work'), lanes: [work].filter(Boolean) },
    { key: 'load', title: t('clusters.page.load'), lanes: [load('cpu', 'CPU', cpu), load('mem', t('hosts.chart.memory'), mem)].filter(Boolean) },
  ].filter((g) => g.lanes.length)
}

const EVENT_TONE = { node_down: 'crit', node_ready: 'ok', node_added: 'ok', node_removed: 'off', node_drain: 'off', node_active: 'ok', service_added: 'ok', service_removed: 'off', service_short: 'warn', service_full: 'ok', service_updated: 'ok', service_rollback: 'warn', leader: 'off', silent: 'crit' }
/** Event line; e: { at, kind, subject, detail } */
export const clusterEvent = (e, i) => ({
  id: `${e.at}-${i}`, at: typeof e.at === 'number' ? e.at : Date.parse(e.at), tone: EVENT_TONE[e.kind] ?? 'off',
  text: t(`clusters.event.${EVENT_TONE[e.kind] ? e.kind : 'other'}`, { name: e.subject }), detail: e.kind === 'service_short' && REASONS.includes(e.detail) ? reasonText(e.detail) : e.detail,
})

/** One command for the whole cluster: Swarm itself puts an agent on every server, new ones too */
export const swarmCommand = ({ url, token, pin, image }) => [
  'docker service create --name kazami-agent \\',
  '  --mode global --network host \\',
  '  --read-only --cap-drop ALL --cap-add DAC_READ_SEARCH \\',
  '  --mount type=bind,src=/,dst=/host,ro \\',
  '  --mount type=bind,src=/var/run/docker.sock,dst=/var/run/docker.sock,ro \\',
  '  --mount type=volume,src=kazami-agent,dst=/var/lib/kazami-agent \\',
  `  -e KAZAMI_HUB=${url} \\`,
  `  -e KAZAMI_TOKEN=${token} \\`,
  ...(pin ? [`  -e KAZAMI_HUB_PIN=${pin} \\`] : []),
  `  ${image}`,
].join('\n')
