// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1 h', h6: '6 h', h24: '24 h', d7: '7 d' },
  alert: {
    diskFull: 'Disk je zaplnený na viac ako 90 %',
    restartLoop: 'Kontajner v slučke reštartov',
    agentSilent: 'Agent mlčí',
    healthFailed: 'Healthcheck zlyháva',
    restarts: '{name} · {n} reštart | {name} · {n} reštarty | {name} · {n} reštartov',
    noHeartbeat: 'žiadny heartbeat',
  },
  channel: { retry: '429 · ďalší pokus o {s} s' },
}
