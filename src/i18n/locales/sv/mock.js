// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1 h', h6: '6 h', h24: '24 h', d7: '7 d' },
  alert: {
    diskFull: 'Disken är över 90 % full',
    restartLoop: 'Container i omstartsloop',
    agentSilent: 'Tyst agent',
    healthFailed: 'Hälsokontrollen misslyckas',
    restarts: '{name} · {n} omstart | {name} · {n} omstarter',
    noHeartbeat: 'inget livstecken',
  },
  channel: { retry: '429 · nytt försök om {s} s' },
}
