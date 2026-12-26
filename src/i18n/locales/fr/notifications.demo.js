// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Notification de test',
  discordFailing: '429 Too Many Requests · nouvel essai dans 30 s',
  channels: {
    telegram: 'Astreinte dans Telegram',
    slack: 'Slack infra',
    discord: 'Discord de l’équipe ops',
    email: 'Liste de diffusion SRE',
  },
  routes: {
    crit: 'Toutes les critiques vers incident.io',
    prodCrit: 'Critiques en prod vers l’astreinte',
    prod: 'Toute la prod vers #infra-alerts',
    stage: 'Staging vers Discord',
    default: 'Par défaut',
  },
}
