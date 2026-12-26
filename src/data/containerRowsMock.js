// Containers of the demo fleet
import { reactive } from 'vue'
import { HOSTS } from '@/data/mock'
import { containerLoad, containersOfHost } from '@/lib/containers'
import { containerState, splitImage, stateKey } from '@/lib/containerRows'
import { hostStatus, projectById } from '@/data/fleetMock'

/** Identical services on different hosts joined by a person: "project-stack-service" */
export const joined = reactive(new Set(['prod-proxy-nginx']))
export const serviceKey = (c) => `${c.hostObj.project}-${c.compose}-${c.service}`
/** Kazami itself joins hosts only in a cluster: the same Compose on two servers is more often two different programs */
const serviceId = (c) => (c.swarm || c.kubernetes || joined.has(serviceKey(c)) ? serviceKey(c) : `${serviceKey(c)}-${c.host}`)

/** All containers of the fleet (without the current load, it is added in withLoad) */
export function allContainers() {
  return HOSTS.flatMap((h) =>
    containersOfHost(h.id).map((c) => ({
      ...c,
      hostObj: h,
      hostStatus: hostStatus(h),
      project: projectById(h.project),
      state: containerState(c),
      stateKey: stateKey(c),
      ...splitImage(c.image),
    })),
  )
}

export function withLoad(c, tel) {
  const load = containerLoad(c, tel.hostValue(c.host, 'cpu'), c.hostObj.base.cpu)
  return {
    ...c,
    serviceId: serviceId(c),
    cpuNow: load.cpu,
    memNow: load.memMb,
    memRatio: load.memMb == null ? null : load.memMb / c.memLimitMb,
  }
}
