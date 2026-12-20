// Derived fleet data (lib/fleet.js): container states and problem labels
export default {
  states: {
    ok: 'Работают',
    unhealthy: 'Unhealthy',
    restarting: 'Рестарт-цикл',
    exited: 'Упали',
    silent: 'Нет связи',
    stopped: 'Остановлены',
  },
  badge: {
    restarting: 'рестарт ×{n}',
    exited: 'упал',
    unhealthy: 'unhealthy',
    silent: 'нет данных',
  },
  silentReason: 'агент хоста не отвечает',
}
