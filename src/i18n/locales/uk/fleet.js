// Derived fleet data (lib/fleet.js): container states and problem labels
export default {
  states: {
    ok: 'Працюють',
    unhealthy: 'Unhealthy',
    restarting: 'Цикл перезапусків',
    exited: 'Упали',
    silent: 'Немає зв’язку',
    stopped: 'Зупинені',
  },
  badge: {
    restarting: 'перезапуск ×{n}',
    exited: 'упав',
    unhealthy: 'unhealthy',
    silent: 'немає даних',
  },
  silentReason: 'агент хоста не відповідає',
}
