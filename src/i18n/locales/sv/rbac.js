// Access model: levels, resources and built-in roles (lib/rbac)
export default {
  levels: {
    none: 'Ingen åtkomst',
    read: 'Visa',
    write: 'Redigera',
  },
  resources: {
    hosts: { label: 'Värdar och agenter', hint: 'Lägga till värdar, taggar, ta bort agenter' },
    containers: { label: 'Styrning av containrar', hint: 'Starta, stoppa och starta om där servern tillåter det' },
    telemetry: { label: 'Mätvärden och loggar', hint: 'Mätvärdesutforskaren, sökning i loggar, containrarnas loggar' },
    dashboards: { label: 'Dashboards', hint: 'Skapa och redigera dashboards' },
    alerts: { label: 'Larmregler', hint: 'Trösklar, villkor, allvarsgrad' },
    incidents: { label: 'Larmhantering', hint: 'Kvittera, tysta' },
    notifications: { label: 'Notiser', hint: 'Kanaler och rutter' },
    sources: { label: 'Källor och mottagningsnycklar', hint: 'Ansluta källor, utfärda nycklar' },
    ai: { label: 'Kazami AI', hint: 'AI-chattar om övervakningsdata' },
    projects: { label: 'Projekt', hint: 'Skapa projekt och ändra deras inställningar' },
    users: { label: 'Användare och roller', hint: 'Inbjudningar och roller' },
    org: { label: 'Organisationens inställningar', hint: 'Hubb, SSO, lagringstid, backuper, LLM-nycklar, API-tokens' },
  },
  roles: {
    owner: { name: 'Ägare', description: 'Full åtkomst, även att radera organisationen och överlåta ägarskapet' },
    admin: { name: 'Administratör', description: 'Hanterar allt utom ägarskapet av organisationen' },
    editor: { name: 'Tekniker', description: 'Arbetar med övervakningen: värdar, dashboards, regler, larmhantering' },
    viewer: { name: 'Läsare', description: 'Kan bara titta: diagram, loggar, larm' },
  },
}
