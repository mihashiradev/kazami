// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'Hubul nu răspunde. Verificați conexiunea și încercați din nou.',
  badAnswer: 'Hubul a dat un răspuns neașteptat (cod {status}). Detaliile sunt în logul lui.',
  requestId: 'Numărul cererii: {id}.',
  down: {
    title: 'Hubul nu răspunde',
    text: 'Interfața s-a deschis, dar de la hub nu au venit date. Verificați dacă rulează și dacă poate fi accesat la această adresă.',
    retry: 'Încearcă din nou',
  },
  stub: {
    title: 'Această secțiune nu este conectată încă la hub',
    text: 'Va apărea într-una dintre versiunile următoare. Funcționează acum:',
    profile: 'Profil',
    api: 'API și tokenuri',
    security: 'Securitate',
  },
  link: {
    badTitle: 'Acest link nu funcționează',
    badInvite: 'Cereți persoanei care v-a invitat să trimită din nou invitația.',
    badReset: 'Cereți un link nou pe pagina de autentificare.',
    failed: 'Linkul nu a putut fi verificat',
    toSignIn: 'Mergi la autentificare',
  },
  invite: {
    page: 'Invitație',
    title: 'Invitație în {org}',
    textNew: 'Rolul dvs. este „{role}”. Vă veți autentifica cu {email}: trebuie doar să introduceți numele și să alegeți o parolă.',
    textAccount: 'Rolul dvs. este „{role}”. {email} are deja un cont, așa că nu este nevoie de o parolă nouă.',
    accept: 'Acceptă invitația',
    signIn: 'Autentificare ca {email}',
    textSso: 'Rolul dvs. este „{role}”. Această organizație folosește SSO: autentificați-vă la furnizorul ei ca {email}.',
    orPassword: 'sau cu parolă',
  },
  reset: {
    title: 'Parolă nouă',
    text: 'Pentru contul {email}. Va trebui să vă autentificați din nou pe toate dispozitivele.',
    password: 'Parolă nouă',
    save: 'Salvează parola',
    doneTitle: 'Parola a fost schimbată',
    doneText: 'Autentificați-vă cu noua parolă.',
  },
  mfa: {
    title: 'Este necesară autentificarea în doi pași',
    text: 'Organizația o cere pentru rolul dvs. Configurați o aplicație de autentificare pentru a continua.',
  },
}
