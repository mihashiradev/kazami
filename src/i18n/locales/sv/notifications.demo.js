// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Testnotis',
  discordFailing: '429 Too Many Requests · nytt försök om 30 s',
  channels: {
    telegram: 'Jouren i Telegram',
    slack: 'Infrastruktur i Slack',
    discord: 'Driftteamets Discord',
    email: 'SRE-teamets e-postlista',
  },
  routes: {
    crit: 'Allt kritiskt – till incident.io',
    prodCrit: 'Kritiskt i produktion – till jouren',
    prod: 'All produktion – till #infra-alerts',
    stage: 'Staging – till Discord',
    default: 'Standard',
  },
}
