// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Testbenachrichtigung',
  discordFailing: '429 Too Many Requests · neuer Versuch in 30 s',
  channels: {
    telegram: 'Bereitschaft in Telegram',
    slack: 'Slack Infrastruktur',
    discord: 'Discord des Ops-Teams',
    email: 'Verteiler SRE',
  },
  routes: {
    crit: 'Alles Kritische an incident.io',
    prodCrit: 'Kritisches aus Prod an die Bereitschaft',
    prod: 'Alles aus Prod an #infra-alerts',
    stage: 'Staging an Discord',
    default: 'Standard',
  },
}
