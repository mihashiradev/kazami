// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Geen toegang',
    read: 'Bekijken',
    write: 'Bewerken',
  },
  resources: {
    hosts: { label: 'Hosts en agents', hint: 'Hosts toevoegen, tags, agents verwijderen' },
    containers: { label: 'Containers beheren', hint: 'Starten, stoppen en herstarten waar de server dat toestaat' },
    telemetry: { label: 'Metrics en logs', hint: 'Metrics verkennen, zoeken in logs, logs van containers' },
    dashboards: { label: 'Dashboards', hint: 'Dashboards aanmaken en bewerken' },
    alerts: { label: 'Alertregels', hint: 'Drempels, voorwaarden, ernst' },
    incidents: { label: 'Reageren op alerts', hint: 'Bevestigen, dempen' },
    notifications: { label: 'Meldingen', hint: 'Kanalen en routes' },
    sources: { label: 'Bronnen en ontvangstsleutels', hint: 'Bronnen aansluiten, sleutels uitgeven' },
    ai: { label: 'Kazami AI', hint: 'AI-chats over monitoringgegevens' },
    projects: { label: 'Projecten', hint: 'Projecten aanmaken en instellen' },
    users: { label: 'Gebruikers en rollen', hint: 'Uitnodigingen en rollen' },
    org: { label: 'Organisatie-instellingen', hint: 'Hub, SSO, bewaartermijn, back-ups, LLM-sleutels, API-tokens' },
  },
  roles: {
    owner: { name: 'Eigenaar', description: 'Volledige toegang, ook om de organisatie te verwijderen en het eigendom over te dragen' },
    admin: { name: 'Beheerder', description: 'Beheert alles behalve het eigendom van de organisatie' },
    editor: { name: 'Engineer', description: 'Werkt met de monitoring: hosts, dashboards, regels, reageren op alerts' },
    viewer: { name: 'Lezer', description: 'Alleen bekijken: grafieken, logs, alerts' },
  },
}
