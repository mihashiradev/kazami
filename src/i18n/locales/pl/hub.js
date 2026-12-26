// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'Hub nie odpowiada. Sprawdź połączenie i spróbuj ponownie.',
  badAnswer: 'Hub odpowiedział nieoczekiwanie (kod {status}). Szczegóły są w jego logu.',
  requestId: 'Numer żądania: {id}.',
  down: {
    title: 'Hub nie odpowiada',
    text: 'Interfejs się otworzył, ale z huba nie przyszły żadne dane. Sprawdź, czy działa i czy jest dostępny pod tym adresem.',
    retry: 'Spróbuj ponownie',
  },
  stub: {
    title: 'Ta sekcja nie jest jeszcze połączona z hubem',
    text: 'Pojawi się w jednej z następnych wersji. Już działają:',
    profile: 'Profil',
    api: 'API i tokeny',
    security: 'Bezpieczeństwo',
  },
  link: {
    badTitle: 'Ten link nie działa',
    badInvite: 'Poproś osobę, od której masz zaproszenie, o ponowne wysłanie.',
    badReset: 'Poproś o nowy link na stronie logowania.',
    failed: 'Nie udało się sprawdzić linku',
    toSignIn: 'Przejdź do logowania',
  },
  invite: {
    page: 'Zaproszenie',
    title: 'Zaproszenie do {org}',
    textNew: 'Twoja rola to „{role}”. Będziesz logować się adresem {email}: wpisz tylko imię i ustaw hasło.',
    textAccount: 'Twoja rola to „{role}”. {email} ma już konto, więc nowe hasło nie jest potrzebne.',
    accept: 'Przyjmij zaproszenie',
    signIn: 'Zaloguj się jako {email}',
    textSso: 'Twoja rola to „{role}”. Ta organizacja używa SSO: zaloguj się u jej dostawcy jako {email}.',
    orPassword: 'albo hasłem',
  },
  reset: {
    title: 'Nowe hasło',
    text: 'Dla konta {email}. Na wszystkich urządzeniach trzeba będzie zalogować się ponownie.',
    password: 'Nowe hasło',
    save: 'Zapisz hasło',
    doneTitle: 'Hasło zmienione',
    doneText: 'Zaloguj się nowym hasłem.',
  },
  mfa: {
    title: 'Wymagane 2FA',
    text: 'Organizacja wymaga tego dla Twojej roli. Aby kontynuować, skonfiguruj aplikację uwierzytelniającą.',
  },
}
