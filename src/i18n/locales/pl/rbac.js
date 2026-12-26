// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Brak dostępu',
    read: 'Odczyt',
    write: 'Edycja',
  },
  resources: {
    hosts: { label: 'Hosty i agenci', hint: 'Dodawanie hostów, tagi, usuwanie agentów' },
    containers: { label: 'Sterowanie kontenerami', hint: 'Uruchamianie, zatrzymywanie i restartowanie tam, gdzie pozwala na to serwer' },
    telemetry: { label: 'Metryki i logi', hint: 'Eksplorator metryk, wyszukiwanie w logach, logi kontenerów' },
    dashboards: { label: 'Dashboardy', hint: 'Tworzenie i edycja dashboardów' },
    alerts: { label: 'Reguły alertów', hint: 'Progi, warunki, ważność' },
    incidents: { label: 'Reagowanie na alerty', hint: 'Przejmowanie i wyciszanie' },
    notifications: { label: 'Powiadomienia', hint: 'Kanały i trasy' },
    sources: { label: 'Źródła i klucze ingest', hint: 'Podłączanie źródeł, wydawanie kluczy' },
    ai: { label: 'Kazami AI', hint: 'Czaty z AI o danych monitoringu' },
    projects: { label: 'Projekty', hint: 'Tworzenie projektów i ich ustawienia' },
    users: { label: 'Użytkownicy i role', hint: 'Zaproszenia i role' },
    org: { label: 'Ustawienia organizacji', hint: 'Hub, SSO, retencja, backupy, klucze LLM, tokeny API' },
  },
  roles: {
    owner: { name: 'Właściciel', description: 'Pełny dostęp, łącznie z usunięciem organizacji i przekazaniem własności' },
    admin: { name: 'Administrator', description: 'Zarządza wszystkim oprócz własności organizacji' },
    editor: { name: 'Inżynier', description: 'Pracuje z monitoringiem: hosty, dashboardy, reguły, reagowanie na alerty' },
    viewer: { name: 'Obserwator', description: 'Tylko odczyt: wykresy, logi, alerty' },
  },
}
