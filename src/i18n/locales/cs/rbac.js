// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Bez přístupu',
    read: 'Čtení',
    write: 'Úpravy',
  },
  resources: {
    hosts: { label: 'Hostitelé a agenti', hint: 'Přidávání hostitelů, štítky, odebírání agentů' },
    containers: { label: 'Ovládání kontejnerů', hint: 'Spuštění, zastavení a restart tam, kde to server dovoluje' },
    telemetry: { label: 'Metriky a logy', hint: 'Průzkumník metrik, hledání v lozích, logy kontejnerů' },
    dashboards: { label: 'Dashboardy', hint: 'Vytváření a úpravy dashboardů' },
    alerts: { label: 'Pravidla alertů', hint: 'Prahy, podmínky, závažnost' },
    incidents: { label: 'Reakce na alerty', hint: 'Převzetí, ztlumení' },
    notifications: { label: 'Oznámení', hint: 'Kanály a trasy' },
    sources: { label: 'Zdroje a klíče pro příjem dat', hint: 'Připojování zdrojů, vydávání klíčů' },
    ai: { label: 'Kazami AI', hint: 'AI chaty nad daty monitoringu' },
    projects: { label: 'Projekty', hint: 'Vytváření projektů a jejich nastavení' },
    users: { label: 'Uživatelé a role', hint: 'Pozvánky a role' },
    org: { label: 'Nastavení organizace', hint: 'Hub, SSO, uchovávání dat, zálohy, klíče LLM, API tokeny' },
  },
  roles: {
    owner: { name: 'Vlastník', description: 'Plný přístup včetně smazání organizace a předání vlastnictví' },
    admin: { name: 'Správce', description: 'Spravuje všechno kromě vlastnictví organizace' },
    editor: { name: 'Inženýr', description: 'Pracuje s monitoringem: hostitelé, dashboardy, pravidla, reakce na alerty' },
    viewer: { name: 'Čtenář', description: 'Jen prohlížení: grafy, logy, alerty' },
  },
}
