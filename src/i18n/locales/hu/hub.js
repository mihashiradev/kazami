// Connection to the hub and the pages opened from links in emails
export default {
  offline: 'A hub nem válaszol. Ellenőrizze a kapcsolatot, és próbálja újra.',
  badAnswer: 'A hub váratlan választ adott (kód: {status}). A részletek a naplójában vannak.',
  requestId: 'A kérés száma: {id}.',
  down: {
    title: 'A hub nem válaszol',
    text: 'A felület megnyílt, de a hubtól nem jött adat. Ellenőrizze, hogy fut-e, és elérhető-e ezen a címen.',
    retry: 'Újra',
  },
  stub: {
    title: 'Ez a szakasz még nincs a hubhoz kötve',
    text: 'Az egyik következő verzióban érkezik. Ami már működik:',
    profile: 'Profil',
    api: 'API és tokenek',
    security: 'Biztonság',
  },
  link: {
    badTitle: 'Ez a hivatkozás nem működik',
    badInvite: 'Kérje meg a meghívóját, hogy küldje el újra a meghívót.',
    badReset: 'Kérjen új hivatkozást a bejelentkezési oldalon.',
    failed: 'A hivatkozás nem ellenőrizhető',
    toSignIn: 'Ugrás a bejelentkezéshez',
  },
  invite: {
    page: 'Meghívó',
    title: 'Meghívó ide: {org}',
    textNew: 'A szerepköre: „{role}”. Ezzel az e-mail-címmel fog bejelentkezni: {email}. Csak a nevét kell megadnia, és jelszót választania.',
    textAccount: 'A szerepköre: „{role}”. Ehhez a címhez már tartozik fiók: {email}, ezért nem kell új jelszó.',
    accept: 'Meghívó elfogadása',
    signIn: 'Bejelentkezés: {email}',
    textSso: 'A szerepköre: „{role}”. Ez a szervezet SSO-t használ: jelentkezzen be a szolgáltatójánál ezzel a címmel: {email}.',
    orPassword: 'vagy jelszóval',
  },
  reset: {
    title: 'Új jelszó',
    text: 'Ehhez a fiókhoz: {email}. Utána minden eszközön újra be kell jelentkeznie.',
    password: 'Új jelszó',
    save: 'Jelszó mentése',
    doneTitle: 'A jelszó megváltozott',
    doneText: 'Jelentkezzen be az új jelszóval.',
  },
  mfa: {
    title: 'Kétfaktoros hitelesítés szükséges',
    text: 'A szervezet ezt az Ön szerepköréhez megköveteli. A folytatáshoz állítson be egy hitelesítő alkalmazást.',
  },
}
