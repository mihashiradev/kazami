// Derived fleet data (lib/fleet.js): container states and problem labels
export default {
  states: {
    ok: 'Running',
    unhealthy: 'Unhealthy',
    restarting: 'Restart loop',
    exited: 'Crashed',
    silent: 'Offline',
    stopped: 'Stopped',
  },
  badge: {
    restarting: 'restart ×{n}',
    exited: 'crashed',
    unhealthy: 'unhealthy',
    silent: 'no data',
  },
  silentReason: 'host agent not responding',
}
