// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1h', h6: '6h', h24: '24h', d7: '7d' },
  alert: {
    diskFull: 'Disk over 90% full',
    restartLoop: 'Container in restart loop',
    agentSilent: 'Agent silent',
    healthFailed: 'Failed healthcheck',
    restarts: '{name} · {n} restart | {name} · {n} restarts',
    noHeartbeat: 'no heartbeat',
  },
  channel: { retry: '429 · retry in {s}s' },
}
