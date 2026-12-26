// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Powiadomienie testowe',
  discordFailing: '429 Too Many Requests · ponowienie za 30 s',
  channels: {
    telegram: 'Dyżur na Telegramie',
    slack: 'Slack infrastruktury',
    discord: 'Discord zespołu ops',
    email: 'Lista mailingowa SRE',
  },
  routes: {
    crit: 'Wszystkie krytyczne — do incident.io',
    prodCrit: 'Krytyczne z produkcji — do dyżurnego',
    prod: 'Cała produkcja — do #infra-alerts',
    stage: 'Staging — na Discorda',
    default: 'Domyślna',
  },
}
