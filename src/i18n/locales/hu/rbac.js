// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Nincs hozzáférés',
    read: 'Megtekintés',
    write: 'Szerkesztés',
  },
  resources: {
    hosts: { label: 'Gazdagépek és ügynökök', hint: 'Gazdagépek hozzáadása, címkék, ügynökök eltávolítása' },
    containers: { label: 'Konténerek vezérlése', hint: 'Indítás, leállítás és újraindítás ott, ahol a szerver engedi' },
    telemetry: { label: 'Metrikák és naplók', hint: 'Metrikák lekérdezése, keresés a naplókban, konténernaplók' },
    dashboards: { label: 'Irányítópultok', hint: 'Irányítópultok létrehozása és szerkesztése' },
    alerts: { label: 'Riasztási szabályok', hint: 'Küszöbök, feltételek, súlyosság' },
    incidents: { label: 'Riasztások kezelése', hint: 'Nyugtázás, némítás' },
    notifications: { label: 'Értesítések', hint: 'Csatornák és útvonalak' },
    sources: { label: 'Források és adatküldési kulcsok', hint: 'Források csatlakoztatása, kulcsok kiadása' },
    ai: { label: 'Kazami AI', hint: 'AI-csevegés a monitorozási adatokról' },
    projects: { label: 'Projektek', hint: 'Projektek létrehozása és beállításai' },
    users: { label: 'Felhasználók és szerepkörök', hint: 'Meghívók és szerepkörök' },
    org: { label: 'A szervezet beállításai', hint: 'Hub, SSO, megőrzés, mentések, LLM-kulcsok, API-tokenek' },
  },
  roles: {
    owner: { name: 'Tulajdonos', description: 'Teljes hozzáférés, a szervezet törlése és a tulajdonjog átadása is' },
    admin: { name: 'Adminisztrátor', description: 'Mindent kezel, kivéve a szervezet tulajdonjogát' },
    editor: { name: 'Mérnök', description: 'A monitorozással dolgozik: gazdagépek, irányítópultok, szabályok, riasztások kezelése' },
    viewer: { name: 'Megtekintő', description: 'Csak megtekintés: grafikonok, naplók, riasztások' },
  },
}
