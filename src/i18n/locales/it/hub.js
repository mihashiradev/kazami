// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'L’hub non risponde. Controlla la connessione e riprova.',
  badAnswer: 'L’hub ha dato una risposta inattesa (codice {status}). I dettagli sono nel suo log.',
  requestId: 'Numero della richiesta: {id}.',
  down: {
    title: 'L’hub non risponde',
    text: 'L’interfaccia si è aperta, ma dall’hub non sono arrivati dati. Controlla che sia avviato e raggiungibile a questo indirizzo.',
    retry: 'Riprova',
  },
  stub: {
    title: 'Questa sezione non è ancora collegata all’hub',
    text: 'Arriverà in una delle prossime versioni. Già disponibili:',
    profile: 'Profilo',
    api: 'API e token',
    security: 'Sicurezza',
  },
  link: {
    badTitle: 'Questo link non funziona',
    badInvite: 'Chiedi a chi ti ha invitato di inviare di nuovo l’invito.',
    badReset: 'Richiedi un nuovo link nella pagina di accesso.',
    failed: 'Impossibile verificare il link',
    toSignIn: 'Vai all’accesso',
  },
  invite: {
    page: 'Invito',
    title: 'Invito a {org}',
    textNew: 'Il tuo ruolo è «{role}». Accederai con {email}: basta inserire il nome e scegliere una password.',
    textAccount: 'Il tuo ruolo è «{role}». {email} ha già un account, quindi non serve una nuova password.',
    accept: 'Accetta l’invito',
    signIn: 'Accedi come {email}',
    textSso: 'Il tuo ruolo è «{role}». Questa organizzazione usa SSO: accedi con il suo provider come {email}.',
    orPassword: 'oppure con una password',
  },
  reset: {
    title: 'Nuova password',
    text: 'Per l’account {email}. Dovrai accedere di nuovo su tutti i dispositivi.',
    password: 'Nuova password',
    save: 'Salva password',
    doneTitle: 'Password cambiata',
    doneText: 'Accedi con la nuova password.',
  },
  mfa: {
    title: 'Serve il secondo fattore',
    text: 'L’organizzazione lo richiede per il tuo ruolo. Configura un’app di autenticazione per continuare.',
  },
}
