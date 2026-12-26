// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Notificare de test',
  discordFailing: '429 Too Many Requests · reîncercare în 30 s',
  channels: {
    telegram: 'De gardă în Telegram',
    slack: 'Slack infra',
    discord: 'Discord echipa ops',
    email: 'Lista de email SRE',
  },
  routes: {
    crit: 'Tot ce este critic → incident.io',
    prodCrit: 'Critic în prod → de gardă',
    prod: 'Tot din prod → #infra-alerts',
    stage: 'Staging → Discord',
    default: 'Implicită',
  },
}
