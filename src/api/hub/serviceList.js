// @ts-check
import { computed } from 'vue'
import { api } from '../client'
import { containerRows, projectOf, useFleetContainers } from './fleet'
import { useList } from './list'
import { MB } from './page'
import { isProblem, splitImage } from '@/lib/containerRows'
import { SERVICE_STATE, classify, requestNumbers } from '@/lib/services'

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
  return {
    id: p.id, name: p.name, stack: p.stack, project: projectOf(p.project), origin: p.origin, swarm: p.swarm, joined: p.joined, twins: p.twins,
    ...classify(p.name, p.stack, images[0]?.repo ?? ''),
    containers, hosts: p.hosts, running: p.running, total: p.total, instances: p.instances, sources: p.sources, restarts: p.restarts,
    versions: [...new Set([...images.map((i) => i.tag), ...(images.length ? [] : p.instances.map((i) => i.version))].filter(Boolean))],
    stateKey: p.state, ...SERVICE_STATE[p.state],
    reason: containers.find(isProblem)?.reason ?? '',
    cpu: p.metrics.cpu, mem: p.metrics.memory == null ? null : p.metrics.memory / MB,
    metrics: rate == null ? 'none' : 'on',
    main: rate == null ? [] : requestNumbers({ rps: rate, err: errors ?? 0, p95: latency == null ? null : latency * 1000 }),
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
}
