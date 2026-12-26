// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'Der Hub antwortet nicht. Prüfen Sie die Verbindung und versuchen Sie es noch einmal.',
  badAnswer: 'Der Hub hat unerwartet geantwortet (Code {status}). Einzelheiten stehen in seinem Log.',
  requestId: 'Nummer der Anfrage: {id}.',
  down: {
    title: 'Der Hub antwortet nicht',
    text: 'Die Oberfläche ist geladen, aber vom Hub kamen keine Daten. Prüfen Sie, ob er läuft und unter dieser Adresse erreichbar ist.',
    retry: 'Noch einmal versuchen',
  },
  stub: {
    title: 'Dieser Bereich ist noch nicht mit dem Hub verbunden',
    text: 'Er kommt in einer der nächsten Versionen. Bereits verfügbar:',
    profile: 'Profil',
    api: 'API und Token',
    security: 'Sicherheit',
  },
  link: {
    badTitle: 'Dieser Link funktioniert nicht',
    badInvite: 'Bitten Sie die Person, die Sie eingeladen hat, die Einladung noch einmal zu senden.',
    badReset: 'Fordern Sie auf der Anmeldeseite einen neuen Link an.',
    failed: 'Der Link konnte nicht geprüft werden',
    toSignIn: 'Zur Anmeldung',
  },
  invite: {
    page: 'Einladung',
    title: 'Einladung zu {org}',
    textNew: 'Ihre Rolle ist „{role}“. Sie melden sich mit {email} an: Geben Sie nur noch Ihren Namen ein und wählen Sie ein Passwort.',
    textAccount: 'Ihre Rolle ist „{role}“. Für {email} gibt es bereits ein Konto, ein neues Passwort ist nicht nötig.',
    accept: 'Einladung annehmen',
    signIn: 'Als {email} anmelden',
    textSso: 'Ihre Rolle ist „{role}“. Diese Organisation nutzt SSO: Melden Sie sich bei ihrem Provider als {email} an.',
    orPassword: 'oder mit Passwort',
  },
  reset: {
    title: 'Neues Passwort',
    text: 'Für das Konto {email}. Danach müssen Sie sich auf allen Geräten neu anmelden.',
    password: 'Neues Passwort',
    save: 'Passwort speichern',
    doneTitle: 'Passwort geändert',
    doneText: 'Melden Sie sich mit dem neuen Passwort an.',
  },
  mfa: {
    title: 'Zweiter Faktor erforderlich',
    text: 'Ihre Organisation verlangt ihn für Ihre Rolle. Richten Sie eine Authenticator-App ein, um fortzufahren.',
  },
}
