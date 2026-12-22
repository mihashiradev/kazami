// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Тестовое уведомление',
  discordFailing: '429 Too Many Requests · повтор через 30 с',
  channels: {
    telegram: 'On-call в Telegram',
    slack: 'Slack инфраструктуры',
    discord: 'Discord команды ops',
    email: 'Рассылка SRE',
  },
  routes: {
    crit: 'Всё критичное — в incident.io',
    prodCrit: 'Критичное в проде — дежурному',
    prod: 'Весь прод — в #infra-alerts',
    stage: 'Staging — в Discord',
    default: 'По умолчанию',
  },
}
