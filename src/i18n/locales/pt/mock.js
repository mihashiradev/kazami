// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1h', h6: '6h', h24: '24h', d7: '7d' },
  alert: {
    diskFull: 'Disco com mais de 90% ocupado',
    restartLoop: 'Contentor em ciclo de reinícios',
    agentSilent: 'Agente sem comunicar',
    healthFailed: 'O healthcheck falha',
    restarts: '{name} · {n} reinício | {name} · {n} reinícios',
    noHeartbeat: 'sem heartbeat',
  },
  channel: { retry: '429 · repetição em {s} s' },
}
