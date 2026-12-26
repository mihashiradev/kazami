// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'De hub reageert niet. Controleer je verbinding en probeer het opnieuw.',
  badAnswer: 'De hub gaf een onverwacht antwoord (code {status}). Zie het log van de hub voor details.',
  requestId: 'Nummer van het verzoek: {id}.',
  down: {
    title: 'De hub reageert niet',
    text: 'De interface is geopend, maar er kwamen geen gegevens van de hub. Controleer of hij draait en op dit adres bereikbaar is.',
    retry: 'Opnieuw proberen',
  },
  stub: {
    title: 'Dit onderdeel is nog niet met de hub verbonden',
    text: 'Het komt in een van de volgende versies. Dit werkt al:',
    profile: 'Profiel',
    api: 'API en tokens',
    security: 'Beveiliging',
  },
  link: {
    badTitle: 'Deze link werkt niet',
    badInvite: 'Vraag wie je heeft uitgenodigd om de uitnodiging opnieuw te sturen.',
    badReset: 'Vraag op de inlogpagina een nieuwe link aan.',
    failed: 'De link kon niet worden gecontroleerd',
    toSignIn: 'Naar inloggen',
  },
  invite: {
    page: 'Uitnodiging',
    title: 'Uitnodiging voor {org}',
    textNew: 'Je rol is “{role}”. Je logt in met {email}: vul alleen je naam in en kies een wachtwoord.',
    textAccount: 'Je rol is “{role}”. {email} heeft al een account, dus een nieuw wachtwoord is niet nodig.',
    accept: 'Uitnodiging accepteren',
    signIn: 'Inloggen als {email}',
    textSso: 'Je rol is “{role}”. Deze organisatie gebruikt SSO: log bij de provider in als {email}.',
    orPassword: 'of met een wachtwoord',
  },
  reset: {
    title: 'Nieuw wachtwoord',
    text: 'Voor het account {email}. Je moet daarna op alle apparaten opnieuw inloggen.',
    password: 'Nieuw wachtwoord',
    save: 'Wachtwoord opslaan',
    doneTitle: 'Wachtwoord gewijzigd',
    doneText: 'Log in met je nieuwe wachtwoord.',
  },
  mfa: {
    title: 'Tweestapsverificatie verplicht',
    text: 'Je organisatie verplicht dit voor jouw rol. Stel een authenticator-app in om door te gaan.',
  },
}
