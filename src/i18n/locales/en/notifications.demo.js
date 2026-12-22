// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Test notification',
  discordFailing: '429 Too Many Requests · retry in 30 s',
  channels: {
    telegram: 'On-call in Telegram',
    slack: 'Infra Slack',
    discord: 'Ops team Discord',
    email: 'SRE mailing list',
  },
  routes: {
    crit: 'All critical — to incident.io',
    prodCrit: 'Critical in prod — to on-call',
    prod: 'All prod — to #infra-alerts',
    stage: 'Staging — to Discord',
    default: 'Default',
  },
}
