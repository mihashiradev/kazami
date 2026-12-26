// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1h', h6: '6h', h24: '24h', d7: '7z' },
  alert: {
    diskFull: 'Disc plin peste 90%',
    restartLoop: 'Container care repornește în buclă',
    agentSilent: 'Agentul nu răspunde',
    healthFailed: 'Healthcheck eșuat',
    restarts: '{name} · {n} repornire | {name} · {n} reporniri | {name} · {n} de reporniri',
    noHeartbeat: 'fără heartbeat',
  },
  channel: { retry: '429 · reîncercare în {s}s' },
}
