// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Тестове сповіщення',
  discordFailing: '429 Too Many Requests · повтор через 30 с',
  channels: {
    telegram: 'On-call у Telegram',
    slack: 'Slack інфраструктури',
    discord: 'Discord команди ops',
    email: 'Розсилка SRE',
  },
  routes: {
    crit: 'Усе критичне — в incident.io',
    prodCrit: 'Критичне в проді — черговому',
    prod: 'Весь прод — в #infra-alerts',
    stage: 'Staging — в Discord',
    default: 'За замовчуванням',
  },
}
