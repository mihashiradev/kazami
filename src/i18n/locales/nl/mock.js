// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1u', h6: '6u', h24: '24u', d7: '7d' },
  alert: {
    diskFull: 'Schijf meer dan 90% vol',
    restartLoop: 'Container in een herstartlus',
    agentSilent: 'Agent zwijgt',
    healthFailed: 'Mislukte healthcheck',
    restarts: '{name} · {n} herstart | {name} · {n} herstarts',
    noHeartbeat: 'geen heartbeat',
  },
  channel: { retry: '429 · nieuwe poging over {s}s' },
}
