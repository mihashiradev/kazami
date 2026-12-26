// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Nessun accesso',
    read: 'Lettura',
    write: 'Modifica',
  },
  resources: {
    hosts: { label: 'Host e agenti', hint: 'Aggiunta di host, tag, rimozione di agenti' },
    containers: { label: 'Gestione dei container', hint: 'Avvio, arresto e riavvio dove il server lo consente' },
    telemetry: { label: 'Metriche e log', hint: 'Esplorazione delle metriche, ricerca nei log, log dei container' },
    dashboards: { label: 'Dashboard', hint: 'Creazione e modifica delle dashboard' },
    alerts: { label: 'Regole di alert', hint: 'Soglie, condizioni, gravità' },
    incidents: { label: 'Reazione agli alert', hint: 'Presa in carico, silenzi' },
    notifications: { label: 'Notifiche', hint: 'Canali e route' },
    sources: { label: 'Sorgenti e chiavi di ingestione', hint: 'Collegamento di sorgenti, emissione di chiavi' },
    ai: { label: 'Kazami AI', hint: 'Chat con l’IA sui dati di monitoraggio' },
    projects: { label: 'Progetti', hint: 'Creazione dei progetti e loro impostazioni' },
    users: { label: 'Utenti e ruoli', hint: 'Inviti e ruoli' },
    org: { label: 'Impostazioni dell’organizzazione', hint: 'Hub, SSO, conservazione, backup, chiavi LLM, token API' },
  },
  roles: {
    owner: { name: 'Proprietario', description: 'Accesso completo, compresi l’eliminazione dell’organizzazione e il trasferimento della proprietà' },
    admin: { name: 'Amministratore', description: 'Gestisce tutto tranne la proprietà dell’organizzazione' },
    editor: { name: 'Tecnico', description: 'Lavora con il monitoraggio: host, dashboard, regole, reazione agli alert' },
    viewer: { name: 'Lettore', description: 'Sola lettura: grafici, log, alert' },
  },
}
