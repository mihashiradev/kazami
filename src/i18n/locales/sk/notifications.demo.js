// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Skúšobná notifikácia',
  discordFailing: '429 Too Many Requests · ďalší pokus o 30 s',
  channels: {
    telegram: 'Pohotovosť v Telegrame',
    slack: 'Infra Slack',
    discord: 'Discord tímu Ops',
    email: 'E-mailová skupina SRE',
  },
  routes: {
    crit: 'Všetko kritické → incident.io',
    prodCrit: 'Kritické v produkcii → pohotovosť',
    prod: 'Všetko z produkcie → #infra-alerts',
    stage: 'Staging → Discord',
    default: 'Predvolené',
  },
}
