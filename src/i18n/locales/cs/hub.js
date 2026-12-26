// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'Hub neodpovídá. Zkontrolujte připojení a zkuste to znovu.',
  badAnswer: 'Hub odpověděl nečekaně (kód {status}). Podrobnosti najdete v jeho logu.',
  requestId: 'Číslo požadavku: {id}.',
  down: {
    title: 'Hub neodpovídá',
    text: 'Rozhraní se otevřelo, ale z hubu nepřišla žádná data. Zkontrolujte, že hub běží a je na této adrese dostupný.',
    retry: 'Zkusit znovu',
  },
  stub: {
    title: 'Tato sekce ještě není napojená na hub',
    text: 'Přibude v některé z příštích verzí. Už teď funguje:',
    profile: 'Profil',
    api: 'API a tokeny',
    security: 'Zabezpečení',
  },
  link: {
    badTitle: 'Tento odkaz nefunguje',
    badInvite: 'Požádejte toho, kdo vás pozval, ať pošle pozvánku znovu.',
    badReset: 'Vyžádejte si nový odkaz na přihlašovací stránce.',
    failed: 'Odkaz se nepodařilo ověřit',
    toSignIn: 'Přejít na přihlášení',
  },
  invite: {
    page: 'Pozvánka',
    title: 'Pozvánka do {org}',
    textNew: 'Vaše role je „{role}“. Přihlašovat se budete jako {email}: stačí zadat jméno a zvolit heslo.',
    textAccount: 'Vaše role je „{role}“. {email} už účet má, nové heslo není potřeba.',
    accept: 'Přijmout pozvánku',
    signIn: 'Přihlásit se jako {email}',
    textSso: 'Vaše role je „{role}“. Tato organizace používá SSO: přihlaste se u jejího poskytovatele jako {email}.',
    orPassword: 'nebo heslem',
  },
  reset: {
    title: 'Nové heslo',
    text: 'Pro účet {email}. Na všech zařízeních se budete muset přihlásit znovu.',
    password: 'Nové heslo',
    save: 'Uložit heslo',
    doneTitle: 'Heslo změněno',
    doneText: 'Přihlaste se novým heslem.',
  },
  mfa: {
    title: 'Je potřeba dvoufázové ověření',
    text: 'Vaše organizace ho pro vaši roli vyžaduje. Pokračujte nastavením ověřovací aplikace.',
  },
}
