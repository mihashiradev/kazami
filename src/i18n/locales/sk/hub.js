// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'Hub neodpovedá. Skontrolujte pripojenie a skúste to znova.',
  badAnswer: 'Hub vrátil neočakávanú odpoveď (kód {status}). Podrobnosti nájdete v jeho logu.',
  requestId: 'Číslo požiadavky: {id}.',
  down: {
    title: 'Hub neodpovedá',
    text: 'Rozhranie sa otvorilo, ale z hubu neprišli žiadne dáta. Skontrolujte, či beží a či je na tejto adrese dostupný.',
    retry: 'Skúsiť znova',
  },
  stub: {
    title: 'Táto sekcia ešte nie je napojená na hub',
    text: 'Pribudne v niektorej z ďalších verzií. Teraz funguje:',
    profile: 'Profil',
    api: 'API a tokeny',
    security: 'Zabezpečenie',
  },
  link: {
    badTitle: 'Tento odkaz nefunguje',
    badInvite: 'Požiadajte toho, kto vás pozval, aby pozvánku poslal znova.',
    badReset: 'Vyžiadajte si nový odkaz na stránke prihlásenia.',
    failed: 'Odkaz sa nepodarilo overiť',
    toSignIn: 'Prejsť na prihlásenie',
  },
  invite: {
    page: 'Pozvánka',
    title: 'Pozvánka do organizácie {org}',
    textNew: 'Vaša rola je „{role}“. Prihlasovať sa budete ako {email}: stačí zadať meno a zvoliť si heslo.',
    textAccount: 'Vaša rola je „{role}“. {email} už účet má, nové heslo netreba.',
    accept: 'Prijať pozvánku',
    signIn: 'Prihlásiť sa ako {email}',
    textSso: 'Vaša rola je „{role}“. Táto organizácia používa SSO: prihláste sa u jej poskytovateľa ako {email}.',
    orPassword: 'alebo heslom',
  },
  reset: {
    title: 'Nové heslo',
    text: 'Pre účet {email}. Na všetkých zariadeniach sa budete musieť prihlásiť znova.',
    password: 'Nové heslo',
    save: 'Uložiť heslo',
    doneTitle: 'Heslo je zmenené',
    doneText: 'Prihláste sa novým heslom.',
  },
  mfa: {
    title: 'Vyžaduje sa dvojfaktorové overenie',
    text: 'Organizácia ho pre vašu rolu vyžaduje. Ak chcete pokračovať, nastavte si overovaciu aplikáciu.',
  },
}
