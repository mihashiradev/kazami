// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1 h', h6: '6 h', h24: '24 h', d7: '7 d' },
  alert: {
    diskFull: 'Festplatte über 90 % voll',
    restartLoop: 'Container in Neustartschleife',
    agentSilent: 'Agent meldet sich nicht',
    healthFailed: 'Healthcheck schlägt fehl',
    restarts: '{name} · {n} Neustart | {name} · {n} Neustarts',
    noHeartbeat: 'kein Heartbeat',
  },
  channel: { retry: '429 · neuer Versuch in {s} s' },
}
