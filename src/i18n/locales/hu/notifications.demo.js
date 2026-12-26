// Demo data of channels and routes: t('notifications.demo.…'). Not included in the hub build
export default {
  testAlert: 'Tesztértesítés',
  discordFailing: '429 Too Many Requests · újrapróbálás 30 s múlva',
  channels: {
    telegram: 'Ügyelet a Telegramon',
    slack: 'Infra a Slacken',
    discord: 'Üzemeltetés a Discordon',
    email: 'SRE levelezőlista',
  },
  routes: {
    crit: 'Minden kritikus — incident.io',
    prodCrit: 'Kritikus a prodban — ügyelet',
    prod: 'A teljes prod — #infra-alerts',
    stage: 'Staging — Discord',
    default: 'Alapértelmezett',
  },
}
