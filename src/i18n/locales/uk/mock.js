// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Орбіта' },
  period: { h1: '1г', h6: '6г', h24: '24г', d7: '7д' },
  alert: {
    diskFull: 'Диск заповнений більш ніж на 90%',
    restartLoop: 'Контейнер у циклі перезапусків',
    agentSilent: 'Агент мовчить',
    healthFailed: 'Невдалий healthcheck',
    restarts: '{name} · {n} перезапуск | {name} · {n} перезапуски | {name} · {n} перезапусків',
    noHeartbeat: 'немає heartbeat',
  },
  channel: { retry: '429 · повтор через {s} с' },
}
