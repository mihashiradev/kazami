// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Орбита' },
  period: { h1: '1ч', h6: '6ч', h24: '24ч', d7: '7д' },
  alert: {
    diskFull: 'Диск заполнен более чем на 90%',
    restartLoop: 'Контейнер в рестарт-цикле',
    agentSilent: 'Агент молчит',
    healthFailed: 'Проваленный healthcheck',
    restarts: '{name} · {n} рестарт | {name} · {n} рестарта | {name} · {n} рестартов',
    noHeartbeat: 'нет heartbeat',
  },
  channel: { retry: '429 · повтор через {s} с' },
}
