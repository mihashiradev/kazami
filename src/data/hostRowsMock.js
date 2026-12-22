// Host rows of the demo fleet: current values from telemetry and firing alerts
import { ALERTS, HUB } from '@/data/mock'
import { hostStatus, projectById } from '@/data/fleetMock'

const firingByHost = ALERTS.filter((a) => a.state === 'firing').reduce((acc, a) => {
  acc[a.host] = (acc[a.host] ?? 0) + 1
  return acc
}, {})

export const alertsOf = (hostId) => firingByHost[hostId] ?? 0

export const isProblemHost = (h) => !h.online || alertsOf(h.id) > 0 || h.containers.running < h.containers.total

export function hostRow(h, tel) {
  const v = (key) => (h.online ? tel.hostValue(h.id, key) : null)
  return {
    host: h,
    id: h.id,
    project: projectById(h.project),
    status: hostStatus(h),
    cpu: v('cpu'),
    mem: v('mem'),
    disk: v('disk'),
    load: v('load'),
    net: v('net'),
    temp: v('temp'),
    trend: tel.state.series[h.id].cpu,
    alerts: alertsOf(h.id),
    problem: isProblemHost(h),
    ctrDown: h.containers.total - h.containers.running,
    agentOld: h.agent !== HUB.version,
    notes: [],
  }
}
