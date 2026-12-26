// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Bez prístupu',
    read: 'Čítanie',
    write: 'Úpravy',
  },
  resources: {
    hosts: { label: 'Hosty a agenty', hint: 'Pridávanie hostov, tagy, odstraňovanie agentov' },
    containers: { label: 'Ovládanie kontajnerov', hint: 'Spustenie, zastavenie a reštart tam, kde to server dovolí' },
    telemetry: { label: 'Metriky a logy', hint: 'Prieskumník metrík, hľadanie v logoch, logy kontajnerov' },
    dashboards: { label: 'Dashboardy', hint: 'Vytváranie a úprava dashboardov' },
    alerts: { label: 'Pravidlá alertov', hint: 'Prahy, podmienky, závažnosť' },
    incidents: { label: 'Reakcia na alerty', hint: 'Potvrdenie, stlmenie' },
    notifications: { label: 'Notifikácie', hint: 'Kanály a smerovania' },
    sources: { label: 'Zdroje a kľúče na príjem dát', hint: 'Pripájanie zdrojov, vydávanie kľúčov' },
    ai: { label: 'Kazami AI', hint: 'Chaty s AI nad dátami monitoringu' },
    projects: { label: 'Projekty', hint: 'Vytváranie projektov a ich nastavenia' },
    users: { label: 'Používatelia a roly', hint: 'Pozvánky a roly' },
    org: { label: 'Nastavenia organizácie', hint: 'Hub, SSO, uchovávanie dát, zálohy, kľúče LLM, API tokeny' },
  },
  roles: {
    owner: { name: 'Vlastník', description: 'Plný prístup vrátane vymazania organizácie a prevodu vlastníctva' },
    admin: { name: 'Správca', description: 'Spravuje všetko okrem vlastníctva organizácie' },
    editor: { name: 'Technik', description: 'Pracuje s monitoringom: hosty, dashboardy, pravidlá, reakcia na alerty' },
    viewer: { name: 'Čitateľ', description: 'Iba prezerá: grafy, logy, alerty' },
  },
}
