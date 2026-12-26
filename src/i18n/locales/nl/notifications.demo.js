// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Testmelding',
  discordFailing: '429 Too Many Requests · nieuwe poging over 30 s',
  channels: {
    telegram: 'Storingsdienst in Telegram',
    slack: 'Slack van infra',
    discord: 'Discord van het opsteam',
    email: 'Mailinglijst SRE',
  },
  routes: {
    crit: 'Alles wat kritiek is naar incident.io',
    prodCrit: 'Kritiek in productie naar de storingsdienst',
    prod: 'Hele productie naar #infra-alerts',
    stage: 'Staging naar Discord',
    default: 'Standaard',
  },
}
