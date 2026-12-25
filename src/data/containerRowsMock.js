// Containers of the demo fleet
import { HOSTS } from '@/data/mock'
import { containerLoad, containersOfHost } from '@/lib/containers'
import { containerState, splitImage, stateKey } from '@/lib/containerRows'
import { hostStatus, projectById } from '@/data/fleetMock'

/** All containers of the fleet (without the current load, it is added in withLoad) */
export function allContainers() {
  return HOSTS.flatMap((h) =>
    containersOfHost(h.id).map((c) => ({
      ...c,
      hostObj: h,
      hostStatus: hostStatus(h),
      project: projectById(h.project),
      serviceId: `${h.project}-${c.compose}-${c.service}`, // one program in all copies of the project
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
    cpuNow: load.cpu,
    memNow: load.memMb,
    memRatio: load.memMb == null ? null : load.memMb / c.memLimitMb,
  }
}
