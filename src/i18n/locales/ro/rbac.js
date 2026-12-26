// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Fără acces',
    read: 'Vizualizare',
    write: 'Modificare',
  },
  resources: {
    hosts: { label: 'Hosturi și agenți', hint: 'Adăugarea hosturilor, taguri, eliminarea agenților' },
    containers: { label: 'Controlul containerelor', hint: 'Pornire, oprire și repornire acolo unde serverul permite' },
    telemetry: { label: 'Metrici și loguri', hint: 'Exploratorul de metrici, căutarea în loguri, logurile containerelor' },
    dashboards: { label: 'Dashboarduri', hint: 'Crearea și modificarea dashboardurilor' },
    alerts: { label: 'Reguli de alertă', hint: 'Praguri, condiții, severitate' },
    incidents: { label: 'Răspuns la alerte', hint: 'Preluare, silențiere' },
    notifications: { label: 'Notificări', hint: 'Canale și rute' },
    sources: { label: 'Surse și chei de ingestie', hint: 'Conectarea surselor, emiterea cheilor' },
    ai: { label: 'Kazami AI', hint: 'Chaturi cu AI despre datele de monitorizare' },
    projects: { label: 'Proiecte', hint: 'Crearea proiectelor și setările lor' },
    users: { label: 'Utilizatori și roluri', hint: 'Invitații și roluri' },
    org: { label: 'Setările organizației', hint: 'Hub, SSO, retenție, backupuri, chei LLM, tokenuri API' },
  },
  roles: {
    owner: { name: 'Proprietar', description: 'Acces complet, inclusiv ștergerea organizației și transferul proprietății' },
    admin: { name: 'Administrator', description: 'Administrează tot, în afară de proprietatea asupra organizației' },
    editor: { name: 'Inginer', description: 'Lucrează cu monitorizarea: hosturi, dashboarduri, reguli, răspuns la alerte' },
    viewer: { name: 'Observator', description: 'Numai vizualizare: grafice, loguri, alerte' },
  },
}
