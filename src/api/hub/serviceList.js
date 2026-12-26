// @ts-check
import { computed } from 'vue'
import { api } from '../client'
import { clusterOfService, useClusters } from './clusters'
import { containerRows, projectOf, useFleetContainers } from './fleet'
import { useList } from './list'
import { MB } from './page'
import { isProblem, splitImage } from '@/lib/containerRows'
import { SERVICE_STATE, classify, requestNumbers } from '@/lib/services'
import { TYPES, numbersOf } from '@/lib/types'

// Services: the hub assembles them, and their containers are the same rows as in the "Containers" section
export const serviceList = useList(['hosts', 'containers', 'sources'], async (org) => (await api('get', '/orgs/{org}/services', { params: { org } })).items)

/**
 * A service row from the hub response.
 * @param {any} p
 * @param {Map<string, any>} boxes container rows by "host/name"
 */
export function serviceRowOf(p, boxes) {
  const images = p.images.map(splitImage)
  const containers = p.containers.map((c) => boxes.get(`${c.host}/${c.name}`)).filter(Boolean)
  const { rate, errors, latency } = p.requests
  const what = classify(p.name, p.stack, images[0]?.repo ?? '', TYPES[p.type] ? p.type : null)
  const typed = what.type ? numbersOf(what.type, p.numbers) : []
  const connected = typed.length > 0 || (!!what.type && p.sources.some((x) => x.type))
  return {
    id: p.id, name: p.name, stack: p.stack, project: projectOf(p.project), origin: p.origin, swarm: p.swarm, kubernetes: p.kubernetes, joined: p.joined, twins: p.twins,
    ...what, typeChosen: p.typeChosen,
    containers, hosts: p.hosts, running: p.running, total: p.total, instances: p.instances, sources: p.sources, restarts: p.restarts,
    versions: [...new Set([...images.map((i) => i.tag), ...(images.length ? [] : p.instances.map((i) => i.version))].filter(Boolean))],
    stateKey: p.state, ...SERVICE_STATE[p.state],
    reason: containers.find(isProblem)?.reason ?? '',
    cpu: p.metrics.cpu, mem: p.metrics.memory == null ? null : p.metrics.memory / MB,
    // off — more is known about the program than the agent sees, but metrics are not connected yet
    /** The cluster knows how many containers are needed and why there are fewer */
    cluster: clusterOfService(p.id),
    metrics: what.type ? (connected ? 'on' : 'off') : rate == null ? 'none' : 'on',
    main: [...(rate == null ? [] : requestNumbers({ rps: rate, err: errors ?? 0, p95: latency == null ? null : latency * 1000 })), ...typed],
  }
}

export const boxesOf = (rows) => new Map(rows.map((c) => [c.id, c]))

export const serviceRows = computed(() => {
  const boxes = boxesOf(containerRows.value)
  return serviceList.items.value.map((p) => serviceRowOf(p, boxes))
})

/** Keeps the list loaded while the component is alive */
export function useServiceRows() {
  serviceList.use()
  useFleetContainers()
  useClusters()
}
