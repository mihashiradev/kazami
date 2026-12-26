// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Zkušební oznámení',
  discordFailing: '429 Too Many Requests · další pokus za 30 s',
  channels: {
    telegram: 'Pohotovost v Telegramu',
    slack: 'Slack infrastruktury',
    discord: 'Discord provozního týmu',
    email: 'E-mailová skupina SRE',
  },
  routes: {
    crit: 'Vše kritické – do incident.io',
    prodCrit: 'Kritické z produkce – pohotovosti',
    prod: 'Celá produkce – do #infra-alerts',
    stage: 'Staging – do Discordu',
    default: 'Výchozí',
  },
}
