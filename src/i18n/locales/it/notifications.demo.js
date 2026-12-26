// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Notifica di prova',
  discordFailing: '429 Too Many Requests · nuovo tentativo tra 30 s',
  channels: {
    telegram: 'Reperibili su Telegram',
    slack: 'Slack Infra',
    discord: 'Discord del team ops',
    email: 'Mailing list SRE',
  },
  routes: {
    crit: 'Tutti i critici: a incident.io',
    prodCrit: 'Critici in produzione: ai reperibili',
    prod: 'Tutta la produzione: a #infra-alerts',
    stage: 'Staging: su Discord',
    default: 'Predefinita',
  },
}
