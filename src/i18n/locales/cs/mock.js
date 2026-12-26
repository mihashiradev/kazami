// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1 h', h6: '6 h', h24: '24 h', d7: '7 d' },
  alert: {
    diskFull: 'Disk zaplněný z více než 90 %',
    restartLoop: 'Kontejner ve smyčce restartů',
    agentSilent: 'Agent se neozývá',
    healthFailed: 'Healthcheck selhal',
    restarts: '{name} · {n} restart | {name} · {n} restarty | {name} · {n} restartů',
    noHeartbeat: 'bez heartbeatu',
  },
  channel: { retry: '429 · další pokus za {s} s' },
}
