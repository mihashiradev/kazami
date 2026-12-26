// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1h', h6: '6h', h24: '24h', d7: '7g' },
  alert: {
    diskFull: 'Disco pieno oltre il 90%',
    restartLoop: 'Container in loop di riavvii',
    agentSilent: 'L’agente non risponde',
    healthFailed: 'Healthcheck fallito',
    restarts: '{name} · {n} riavvio | {name} · {n} riavvii',
    noHeartbeat: 'nessun heartbeat',
  },
  channel: { retry: '429 · nuovo tentativo tra {s} s' },
}
