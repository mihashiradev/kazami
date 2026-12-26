// Clusters: state in words, reasons and row order. The same for the demo and the hub
import { agoText } from '@/lib/format'
import { t, te } from '@/i18n'

/** Which clusters Kazami supports */
export const CLUSTER_KIND = { swarm: 'Docker Swarm', kubernetes: 'Kubernetes' }
export const isKube = (kind) => kind === 'kubernetes'
/** Cluster words: Kubernetes has nodes and pods, the others have servers and containers. The key is without clusters. */
export const say = (kind, key, ...args) => t(isKube(kind) && te(`clusters.kube.${key}`) ? `clusters.kube.${key}` : `clusters.${key}`, ...args)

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
  if (c.problem === 'no_agent') return t('clusters.phrase.noAgent')
  if (c.state === 'silent') return t('clusters.phrase.silent')
  if (c.problem === 'no_leader') return t('clusters.phrase.noLeader')
  const part = (key, n) => n && say(c.kind, `phrase.${key}`, n)
  const what = [
    part('nodes', c.nodes.filter(badNode).length), part('pressure', c.nodes.filter((n) => !badNode(n) && n.pressure?.length).length),
    part('services', c.services.filter(isShort).length), part('stuck', c.services.filter((s) => s.stuck).length),
  ].filter(Boolean)
  if (!what.length) return t('clusters.phrase.ok', { nodes: say(c.kind, 'nodes', c.nodes.length), services: t('clusters.services', c.services.length) })
  const last = what.pop()
  return t('clusters.phrase.but', { what: what.length ? what.join(', ') + t('clusters.phrase.and') + last : last })
}

const REASONS = ['no_place', 'image', 'exit', 'start', 'health', 'node', 'starting']
/** Why a slot is empty. An unknown code is from a newer hub */
export const reasonText = (code, kind) => say(kind, `reason.${REASONS.includes(code) ? code : 'other'}`)
/** What is wrong with the service: containers are missing, or the new version does not start and the old one runs */
export function troubleText(s, kind) {
  const why = reasonText(s.trouble.reason, kind)
  return s.stuck ? t('clusters.reason.stuck', { why: why[0].toLowerCase() + why.slice(1) }) : why
}
/** Last run of a job */
export function jobText({ job, running }) {
  if (running) return t('clusters.job.runs')
  if (job.failed) return t('clusters.job.failed', { ago: agoText(Date.parse(job.startedAt)) })
  if (job.succeededAt) return t('clusters.job.ok', { ago: agoText(Date.parse(job.succeededAt)) })
  return t(job.suspended ? 'clusters.job.suspended' : 'clusters.job.never')
}
export const jobDot = ({ job, running }) => (job.failed && !running ? 'crit' : job.suspended || !(running || job.succeededAt) ? 'off' : 'ok')
export const troubleTone = (x) => (x.stuck || x.reason === 'starting' ? 'warn' : 'crit')

/** Cluster server: ready, not responding, in maintenance */
export function nodeState(n, kind) {
  if (badNode(n)) return { label: say(kind, 'node.down'), dot: 'crit', tone: 'crit' }
  if (n.pressure?.length) return { label: n.pressure.map((p) => t(`clusters.node.${p}`)).join(', '), dot: 'warn', tone: 'warn' }
  if (n.availability === 'drain') return { label: t('clusters.node.drain'), dot: 'off', tone: 'muted' }
  if (n.availability === 'pause') return { label: say(kind, 'node.pause'), dot: 'off', tone: 'muted' }
  return { label: say(kind, 'node.ready'), dot: 'ok', tone: 'ok' }
}
export const roleText = (n, kind) => say(kind, `role.${n.leader ? 'leader' : n.role}`)
const NODE_RANK = (n) => (badNode(n) || n.pressure?.length ? 0 : n.availability !== 'active' ? 1 : 2)
export const sortNodes = (rows) => [...rows].sort((a, b) => NODE_RANK(a) - NODE_RANK(b) || (a.role === 'worker') - (b.role === 'worker') || a.name.localeCompare(b.name, 'en', { numeric: true }))
export const sortClusterServices = (rows) => [...rows].sort((a, b) => isShort(b) - isShort(a) || !!b.trouble - !!a.trouble || !!b.job?.failed - !!a.job?.failed || a.stack.localeCompare(b.stack) || a.name.localeCompare(b.name, 'en', { numeric: true }))

const FEW = 5 // this many lines on a lane are still readable
const mean = (list) => (list.length ? list.reduce((a, b) => a + b, 0) / list.length : null)
/** Many servers — the busiest and the average, otherwise a line for each */
function ofNodes(rows, kind) {
  if (rows.length <= FEW) return rows
  const at = (i) => rows.map((r) => r.values[i]).filter((v) => v != null)
  const over = (fn) => rows[0].values.map((_, i) => (at(i).length ? fn(at(i)) : null))
  return [{ name: say(kind, 'page.busiest'), values: over((v) => Math.max(...v)) }, { name: t('clusters.page.average'), values: over(mean) }]
}

/** Page lanes: how many containers are needed and running, and the load of the servers */
export function clusterLanes({ running, desired, cpu, mem }, kind) {
  const last = (v) => v?.findLast((x) => x != null) ?? null
  const work = running && {
    id: 'running', title: say(kind, 'page.containers'), unit: '', decimals: 0, head: 'first',
    sub: last(desired) == null ? '' : t('clusters.page.ofNeeded', { n: last(desired) }), level: last(running) < last(desired) ? 'warn' : 'ok',
    series: [{ name: t('clusters.page.running'), values: running }, { name: t('clusters.page.needed'), values: desired }], colors: ['var(--series-1)', 'var(--series-2)'],
  }
  const load = (id, title, rows) => rows.length && { id, title, unit: '%', decimals: 0, max: 100, head: 'max', series: ofNodes(rows, kind) }
  return [
    { key: 'work', title: t('clusters.page.work'), lanes: [work].filter(Boolean) },
    { key: 'load', title: say(kind, 'page.load'), lanes: [load('cpu', 'CPU', cpu), load('mem', t('hosts.chart.memory'), mem)].filter(Boolean) },
  ].filter((g) => g.lanes.length)
}

const EVENT_TONE = { node_down: 'crit', node_ready: 'ok', node_added: 'ok', node_removed: 'off', node_drain: 'off', node_pause: 'off', node_active: 'ok', service_added: 'ok', service_removed: 'off', service_short: 'warn', service_stuck: 'warn', service_full: 'ok', service_updated: 'ok', service_rollback: 'warn', leader: 'off', silent: 'crit' }
/** Event line; e: { at, kind, subject, detail } */
export const clusterEvent = (e, i, kind) => ({
  id: `${e.at}-${i}`, at: typeof e.at === 'number' ? e.at : Date.parse(e.at), tone: EVENT_TONE[e.kind] ?? 'off',
  text: say(kind, `event.${EVENT_TONE[e.kind] ? e.kind : 'other'}`, { name: e.subject }), detail: ['service_short', 'service_stuck'].includes(e.kind) && REASONS.includes(e.detail) ? reasonText(e.detail, kind) : e.detail,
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

/** Where Kubernetes runs: this decides what the agent is allowed to do */
export const PLACES = ['plain', 'managed', 'openshift']
const quote = (v) => (/^[\w@%+=:,./-]*$/.test(v) ? v : `'${v.replaceAll("'", `'\\''`)}'`)
/** Value for --set-string: a comma separates settings in Helm */
const set = (name, v) => `  --set-string ${quote(`${name}=${v.replace(/[\\,]/g, '\\$&')}`)}`
const chain = (lines) => lines.filter(Boolean).join(' \\\n')

/** Kubernetes: one Helm command or three kubectl ones. Without Helm the file is the same, so a cloud without nodes and OpenShift need Helm */
export function kubeCommands({ url, token, pin, image, chart, chartVersion, manifest, cluster, place }) {
  const at = image.lastIndexOf(':')
  const own = !chartVersion || !image.endsWith(`kazami-agent:${chartVersion}`) // the image is not the one in the chart: a build from source or your own registry
  const helm = chain([
    'helm upgrade --install kazami-agent', `  ${chart}${chartVersion ? ` --version ${chartVersion}` : ''}`,
    '  --namespace kazami --create-namespace', set('hub', url), set('token', token), pin && set('hubPin', pin), cluster && set('cluster', cluster),
    ...(own ? [set('image.repository', image.slice(0, at)), set('image.tag', image.slice(at + 1))] : []),
    place === 'managed' && '  --set node.enabled=false', place === 'openshift' && '  --set openshift=true',
  ])
  const list = [{ value: 'helm', label: 'Helm', code: helm }]
  if (place === 'plain') {
    const literal = (name, v) => v && `  --from-literal=${quote(`${name}=${v}`)}`
    list.push({ value: 'kubectl', label: 'kubectl', code: [
      'kubectl create namespace kazami',
      chain(['kubectl -n kazami create secret generic kazami-agent', literal('KAZAMI_HUB', url), literal('KAZAMI_TOKEN', token), literal('KAZAMI_HUB_PIN', pin), literal('KAZAMI_CLUSTER', cluster)]),
      `kubectl apply -f ${manifest}`,
    ].join('\n') })
  }
  return list
}
