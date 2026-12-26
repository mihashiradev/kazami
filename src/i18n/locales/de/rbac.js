// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Kein Zugriff',
    read: 'Ansehen',
    write: 'Bearbeiten',
  },
  resources: {
    hosts: { label: 'Hosts und Agenten', hint: 'Hosts hinzufügen, Tags, Agenten entfernen' },
    containers: { label: 'Steuerung von Containern', hint: 'Starten, stoppen und neu starten, wo der Server es erlaubt' },
    telemetry: { label: 'Metriken und Logs', hint: 'Metriken abfragen, Logs durchsuchen, Container-Logs' },
    dashboards: { label: 'Dashboards', hint: 'Dashboards erstellen und bearbeiten' },
    alerts: { label: 'Alarmregeln', hint: 'Schwellen, Bedingungen, Schweregrad' },
    incidents: { label: 'Reaktion auf Alarme', hint: 'Quittieren, stummschalten' },
    notifications: { label: 'Benachrichtigungen', hint: 'Kanäle und Routen' },
    sources: { label: 'Quellen und Ingest-Schlüssel', hint: 'Quellen anbinden, Schlüssel ausstellen' },
    ai: { label: 'Kazami AI', hint: 'KI-Chats über die Monitoringdaten' },
    projects: { label: 'Projekte', hint: 'Projekte erstellen und einstellen' },
    users: { label: 'Benutzer und Rollen', hint: 'Einladungen und Rollen' },
    org: { label: 'Organisationseinstellungen', hint: 'Hub, SSO, Aufbewahrung, Backups, LLM-Schlüssel, API-Token' },
  },
  roles: {
    owner: { name: 'Besitzer', description: 'Voller Zugriff, auch zum Löschen und Übertragen der Organisation' },
    admin: { name: 'Administrator', description: 'Verwaltet alles außer dem Besitz der Organisation' },
    editor: { name: 'Engineer', description: 'Arbeitet mit dem Monitoring: Hosts, Dashboards, Regeln, Reaktion auf Alarme' },
    viewer: { name: 'Betrachter', description: 'Nur ansehen: Diagramme, Logs, Alarme' },
  },
}
