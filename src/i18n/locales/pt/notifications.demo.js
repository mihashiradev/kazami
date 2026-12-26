// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Notificação de teste',
  discordFailing: '429 Too Many Requests · repetição em 30 s',
  channels: {
    telegram: 'Piquete no Telegram',
    slack: 'Slack de infraestrutura',
    discord: 'Discord da equipa de operações',
    email: 'Lista de email de SRE',
  },
  routes: {
    crit: 'Todos os críticos — para incident.io',
    prodCrit: 'Críticos em prod — para o piquete',
    prod: 'Tudo de prod — para #infra-alerts',
    stage: 'Staging — para o Discord',
    default: 'Predefinida',
  },
}
