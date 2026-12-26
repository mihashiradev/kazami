// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Notificación de prueba',
  discordFailing: '429 Too Many Requests · reintento en 30 s',
  channels: {
    telegram: 'Guardia en Telegram',
    slack: 'Slack de infraestructura',
    discord: 'Discord del equipo de operaciones',
    email: 'Lista de correo de SRE',
  },
  routes: {
    crit: 'Todas las críticas → incident.io',
    prodCrit: 'Críticas de producción → guardia',
    prod: 'Todo producción → #infra-alerts',
    stage: 'Staging → Discord',
    default: 'Predeterminada',
  },
}
