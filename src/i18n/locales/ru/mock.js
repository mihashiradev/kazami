// Demo data texts (data/mock.js): alert names, events, metric labels
export default {
  org: { orbita: 'Орбита' },
  metric: { mem: 'Память', disk: 'Диск', net: 'Сеть', temp: 'Темп.' },
  unit: { mbps: 'Мбит/с' },
  period: { h1: '1ч', h6: '6ч', h24: '24ч', d7: '7д' },
  alert: {
    diskFull: 'Диск заполнен более чем на 90%',
    restartLoop: 'Контейнер в рестарт-цикле',
    agentSilent: 'Агент молчит',
    healthFailed: 'Проваленный healthcheck',
    restarts: '{name} · {n} рестарт | {name} · {n} рестарта | {name} · {n} рестартов',
    noHeartbeat: 'нет heartbeat',
  },
  event: {
    diskFull: '{host}: диск заполнен на {value}',
    restarting: '{host}: {name} перезапускается',
    agentLost: '{host}: агент перестал отвечать',
    cpuOk: '{host}: CPU вернулся в норму',
  },
  channel: { retry: '429 · повтор через {s} с' },
}
