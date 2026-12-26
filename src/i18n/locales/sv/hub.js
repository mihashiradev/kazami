// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'Hubben svarar inte. Kontrollera anslutningen och försök igen.',
  badAnswer: 'Hubben gav ett oväntat svar (kod {status}). Detaljerna finns i dess logg.',
  requestId: 'Anropets nummer: {id}.',
  down: {
    title: 'Hubben svarar inte',
    text: 'Gränssnittet öppnades, men inga data kom från hubben. Kontrollera att den är igång och går att nå på den här adressen.',
    retry: 'Försök igen',
  },
  stub: {
    title: 'Avsnittet är inte anslutet till hubben än',
    text: 'Det kommer i någon av de närmaste versionerna. Det här fungerar nu:',
    profile: 'Profil',
    api: 'API och tokens',
    security: 'Säkerhet',
  },
  link: {
    badTitle: 'Länken fungerar inte',
    badInvite: 'Be den som bjöd in dig att skicka inbjudan igen.',
    badReset: 'Begär en ny länk på inloggningssidan.',
    failed: 'Kunde inte kontrollera länken',
    toSignIn: 'Gå till inloggningen',
  },
  invite: {
    page: 'Inbjudan',
    title: 'Inbjudan till {org}',
    textNew: 'Din roll är ”{role}”. Du loggar in med {email}: ange bara ditt namn och välj ett lösenord.',
    textAccount: 'Din roll är ”{role}”. {email} har redan ett konto, så inget nytt lösenord behövs.',
    accept: 'Acceptera inbjudan',
    signIn: 'Logga in som {email}',
    textSso: 'Din roll är ”{role}”. Organisationen använder SSO: logga in hos dess leverantör som {email}.',
    orPassword: 'eller med lösenord',
  },
  reset: {
    title: 'Nytt lösenord',
    text: 'För kontot {email}. Du måste logga in igen på alla enheter.',
    password: 'Nytt lösenord',
    save: 'Spara lösenordet',
    doneTitle: 'Lösenordet är ändrat',
    doneText: 'Logga in med ditt nya lösenord.',
  },
  mfa: {
    title: 'Tvåfaktorsautentisering krävs',
    text: 'Din organisation kräver det för din roll. Ställ in en autentiseringsapp för att fortsätta.',
  },
}
