// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Orbita' },
  period: { h1: '1 h', h6: '6 h', h24: '24 h', d7: '7 d' },
  alert: {
    diskFull: 'Disco por encima del 90 %',
    restartLoop: 'Contenedor en bucle de reinicios',
    agentSilent: 'El agente no responde',
    healthFailed: 'Healthcheck fallido',
    restarts: '{name} · {n} reinicio | {name} · {n} reinicios',
    noHeartbeat: 'sin heartbeat',
  },
  channel: { retry: '429 · reintento en {s} s' },
}
